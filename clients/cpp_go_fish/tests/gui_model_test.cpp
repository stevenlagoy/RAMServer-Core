#include "gui/model.hpp"
#include <iostream>
#include <stdexcept>
using namespace ram::gui;
void check(bool condition, const char* message) {
    if (!condition) throw std::runtime_error(message);
}
int main() {
    try {
        auto hand=cards("Q\xe2\x99\xa5,10\xe2\x99\xa3,A\xe2\x99\xa0,Q\xe2\x99\xa6,2S");
        check(hand.size()==5 && hand[0].rank==0 && hand[0].suit=='S' && hand[2].rank==9 && hand[2].suit=='C', "Parse/sort UTF-8 cards");
        check(hand[3].rank==11 && hand[4].rank==11, "Group ranks");
        check(cards("none").empty() && cards("?").empty() && cards("ZC,AH,15D").size()==1, "Invalid and empty cards");
        for(int rank=0;rank<13;++rank) for(int slot=1;slot<=6;++slot) {
            auto a=describe(75,"Request all "+std::string(plurals[rank])+" from Player "+std::to_string(slot));
            check(a.rank==rank && a.target==slot && a.index==75,"Recognize server request");
        }
        for(const char* s:{"Deal cards","Draw a card from the pool","Place a book of queens","Tell Player 2 to Go Fish!","Send the requested kings to Player 2, and draw one card from the pool","Request all aces from Player 7","Request all aces from Player 2 extra","Unknown future action"}) {
            auto a=describe(5,s); check(a.rank==-1 && a.target==-1 && a.text==s && a.index==5,"Preserve non-request action verbatim");
        }
        View v; v.connected=true; v.in_game=true; v.my_action=true; v.actions_loaded=true; v.stamp={"session-A",9};
        v.actions={describe(12,"Request all queens from Player 2"),describe(4,"End your turn")};
        Selection s; s.synchronize(v.stamp); s.rank=11;s.target=2;
        check(s.request(v)==12 && legal_choice(v,v.stamp,4),"Select original action indices");
        s.target=3; check(!s.request(v),"No invented request"); s.target=2;
        v.busy=true; check(!s.request(v)&&!legal_choice(v,v.stamp,4),"Disable while request outstanding"); v.busy=false;
        v.my_action=false; check(!s.request(v),"Not our turn");v.my_action=true;
        v.result=true;check(!s.request(v),"Finished match");v.result=false;
        v.stamp.version++; check(!s.request(v)&&!legal_choice(v,s.stamp,12),"Reject stale snapshot");
        s.synchronize(v.stamp);check(s.rank==-1&&s.target==-1,"Clear stale selection");
        v.stamp.session="session-B"; check(!legal_choice(v,s.stamp,4),"Reject other session");
        std::vector<Player> players(3);
        for (int i=0;i<3;++i) { players[i].slot=i+1; players[i].name="P"+std::to_string(i+1); }
        auto view_with = [](std::initializer_list<unsigned char> bytes) {
            std::string encoded{0,1,0,0,1,3,0,1,0,0,1,2,0,0,2,3,0,0,7,12};
            for(auto b:bytes) encoded+=char(b);
            return encoded;
        };
        check(public_activity(view_with({1,0,1,12}),players)=="P1 asked P2 for queens", "Decode public request");
        check(public_activity(view_with({2,1,0,0,12}),players)=="P2 told P1 to Go Fish!", "Decode public refusal");
        check(public_activity(view_with({3,1,0,52,1,12}),players)=="P2 gave P1 1 card(s) and drew", "Decode response without private card");
        check(public_activity(view_with({5,1,52}),players)=="P2 drew a card", "Hide drawn card identity");
        check(public_activity(view_with({4,0,13}),players)=="P1 placed a book of kings", "Decode public book");
        check(public_activity(view_with({1,0,1,99}),players).empty() && public_activity("x",players).empty(), "Malformed action fallback");
        v.players=players; v.hand={{11,'S'}};
        check(visual_request(v,v.actions[0]),"Represent request with visible rank/target");
        v.hand.clear();check(!visual_request(v,v.actions[0]),"Keep unavailable visual request in raw action list");
        View end;
        end.connected = end.in_game = end.my_action = end.actions_loaded = true;
        end.stamp = {"room", 12};
        check(!forced_end_turn(end), "No legal actions cannot auto-end");
        end.actions = {describe(4, "End your turn")};
        check(forced_end_turn(end) == 4, "Auto-end sole end-turn action");
        end.actions.push_back(describe(5, "Draw a card from the pool"));
        check(!forced_end_turn(end), "Do not auto-end when another action is legal");
        end.actions = {describe(5, "Draw a card from the pool")};
        check(!forced_end_turn(end), "Do not automatically draw");
        end.actions = {describe(4, "End your turn")};
        end.busy = true; check(!forced_end_turn(end), "No automatic move while busy");
        end.busy = false; end.my_action = false;
        check(!forced_end_turn(end), "Cannot end another player's turn");
        end.my_action = true; end.spectator = true;
        check(!forced_end_turn(end), "Cannot end turn as spectator");
        end.spectator = false; end.result = true;
        check(!forced_end_turn(end), "Cannot end turn after result");
        end.result = false; end.connected = false;
        check(!forced_end_turn(end), "Cannot end turn offline");
        end.connected = true; end.actions_loaded = false;
        check(!forced_end_turn(end), "Cannot end turn without loaded actions");
        end.players = players;
        end.players[1].name = "Charlie";
        auto ask = describe(3, "Request all queens from Player 2");
        check(action_label(end, ask) == "Request all queens from Charlie" &&
              ask.text == "Request all queens from Player 2" && ask.index == 3,
              "Display names without altering the server action");
        check(action_label(end, describe(0, "Tell Player 2 to Go Fish!")) ==
              "Tell Charlie to Go Fish!", "Display name in refusal");
        check(action_label(end, describe(0, "Send the requested kings to Player 2, and draw one card from the pool")) ==
              "Send the requested kings to Charlie, and draw one card from the pool", "Display name in transfer");
        check(action_label(end, describe(0, "End your turn")) == "End your turn", "Preserve other labels");
        std::cout<<"GUI model tests passed\n";
    } catch(const std::exception& e) {std::cerr<<e.what()<<'\n';return 1;}
}
