#include "gui/controller.hpp"
#include "client.hpp"
#include <chrono>
#include <future>
#include <iostream>
#include <stdexcept>
#include <thread>

namespace {
using namespace ram::gui;
namespace proto = ram::pb;
namespace asio = boost::asio;
using asio::ip::tcp;
using namespace std::chrono_literals;
void check(bool ok, const char* text) {
    if (!ok) throw std::runtime_error(text);
}
void send(tcp::socket& peer, const proto::ServerMessage& m) {
    auto bytes = m.SerializeAsString();
    const auto n = static_cast<std::uint32_t>(bytes.size());
    std::array<unsigned char,4> head{static_cast<unsigned char>(n>>24),
        static_cast<unsigned char>(n>>16),static_cast<unsigned char>(n>>8),static_cast<unsigned char>(n)};
    asio::write(peer, asio::buffer(head));
    asio::write(peer, asio::buffer(bytes));
}
proto::ClientMessage request(tcp::socket& peer, std::uint64_t seq) {
    std::array<unsigned char,4> h{};
    asio::read(peer,asio::buffer(h));
    const auto n = (std::uint32_t(h[0])<<24)|(std::uint32_t(h[1])<<16)|(std::uint32_t(h[2])<<8)|h[3];
    check(n>0&&n<=65536,"Bad request frame");
    std::string bytes(n,'\0');
    asio::read(peer,asio::buffer(bytes));
    proto::ClientMessage m;
    check(m.ParseFromString(bytes)&&m.sequence()==seq,"Wrong request sequence");
    return m;
}
proto::ServerMessage state(std::uint64_t seq,std::uint64_t version,bool playing,const char* actor="p1") {
    proto::ServerMessage m; m.set_in_reply_to(seq);
    auto* s=m.mutable_state_update();
    s->set_game_id("gofish");s->set_session_id("room");s->set_session_join_token("TOKEN1");
    s->set_status(playing?proto::SESSION_STATUS_IN_PROGRESS:proto::SESSION_STATUS_WAITING);
    s->set_state_version(version);s->set_owner_player_id("p3");
    if(playing) s->set_active_player_id(actor);
    for(int i=1;i<=3;++i) {
        auto* p=s->add_players();auto id="p"+std::to_string(i);
        p->set_player_id(id);p->set_display_name("Player "+std::to_string(i));
        p->set_role(i==3?"Dealer":"player");p->set_connected(true);p->set_ready(playing);
        s->add_player_order(id);
        auto prefix="player_"+std::to_string(i)+"_";
        (*s->mutable_annotations())[prefix+"hand_size"]="7";
        (*s->mutable_annotations())[prefix+"books"]="none";
    }
    (*s->mutable_annotations())["hand"]="Q\xe2\x99\xa0,2\xe2\x99\xa3";
    (*s->mutable_annotations())["pool_size"]="31";
    (*s->mutable_annotations())["turn"]="0";
    return m;
}
void legal(tcp::socket& peer,std::uint64_t seq, bool end_only = false) {
    check(request(peer,seq).legal_actions_request().session_id()=="room","Expected automatic legal request");
    proto::ServerMessage m; m.set_in_reply_to(seq);
    auto* l=m.mutable_legal_actions_response();l->set_player_id("p1");
    if (!end_only) {
        auto* a=l->add_legal_actions();a->set_description("Request all queens from Player 2");
        a->set_payload(std::string("\x01\x00\x01\x0c",4));
    }
    auto* end = l->add_legal_actions();
    end->set_description("End your turn");
    end->set_payload("end-turn-test-payload");
    send(peer,m);
}
template<class Predicate> View wait(Controller& c,Predicate predicate) {
    auto deadline=std::chrono::steady_clock::now()+5s;
    do {
        auto v=c.view(); if(predicate(v)) return v;
        std::this_thread::sleep_for(5ms);
    } while(std::chrono::steady_clock::now()<deadline);
    throw std::runtime_error("Timed out waiting for GUI snapshot: "+c.view().error);
}
} // namespace
int main() {
    try {
        asio::io_context io;
        tcp::acceptor listener(io,{asio::ip::address_v4::loopback(),0});
        auto port=std::to_string(listener.local_endpoint().port());
        std::promise<void> proceed, update;
        auto go=proceed.get_future(), next=update.get_future();
        auto server=std::async(std::launch::async,[&]{
            tcp::socket peer(io);listener.accept(peer);
            check(request(peer,1).has_connect_request(),"Expected handshake");
            check(go.wait_for(5s)==std::future_status::ready,"GUI blocked on connect");
            proto::ServerMessage m;m.set_in_reply_to(1);m.mutable_connect_response()->set_server_protocol_version("1.4");send(peer,m);
            check(request(peer,2).auth_request().display_name()=="Alice","Expected authentication");
            m.Clear();m.set_in_reply_to(2);m.mutable_auth_response()->set_player_id("p1");send(peer,m);
            check(request(peer,3).join_session_request().create_new(),"Expected create");send(peer,state(3,1,false));
            check(request(peer,4).set_ready_request().ready(),"Expected ready");send(peer,state(4,2,true));
            legal(peer,5);
            check(next.wait_for(5s)==std::future_status::ready,"Missing state update signal");
            send(peer,state(0,3,true));legal(peer,6);
            auto a=request(peer,7).action_request();
            check(a.expected_state_version()==3&&a.encoded_action()==std::string("\x01\x00\x01\x0c",4),"Wrong version or payload");
            // The selected request leads to a state where ending the turn is the sole option.
            send(peer,state(7,4,true));
            legal(peer,8,true);
            auto end=request(peer,9).action_request();
            check(end.expected_state_version()==4 && end.encoded_action()=="end-turn-test-payload",
                  "Expected automatic end-turn with the original payload and version");
            send(peer,state(9,5,true,"p2"));
            m.Clear();auto* result=m.mutable_match_result();result->set_session_id("room");result->add_winner_player_ids("p1");result->set_reason(proto::MATCH_END_REASON_COMPLETED);send(peer,m);
            send(peer,state(0,6,false));
            boost::system::error_code ec;std::array<char,1> bytes{};peer.read_some(asio::buffer(bytes),ec);
            check(bool(ec),"Expected connection to close");
        });
        {
            Controller c;
            Command connect{Op::connect};connect.host="127.0.0.1";connect.port=port;connect.name="Alice";
            check(c.post(connect),"Connect not queued");
            check(c.view().busy&&!c.post(connect),"Busy command exclusion");
            proceed.set_value();
            wait(c,[](const View& v){return v.connected&&!v.busy;});
            check(c.post(Command{Op::create_private}),"Create not queued");
            auto lobby=wait(c,[](const View& v){return v.stamp.session=="room"&&!v.busy;});
            check(lobby.players.size()==3&&lobby.token=="TOKEN1","Incorrect lobby");
            check(c.post(Command{Op::ready}),"Ready not queued");
            auto old=wait(c,[](const View& v){return v.my_action&&v.actions_loaded&&!v.busy;});
            check(old.stamp.version==2&&old.hand.size()==2&&old.actions.size()==2&&old.actions.at(0).rank==11,"Incorrect gameplay model");
            update.set_value();
            auto fresh=wait(c,[](const View& v){return v.stamp.version==3&&v.actions_loaded&&!v.busy;});
            Command move{Op::action};move.stamp=old.stamp;move.index=0;
            check(!c.post(move),"Stale action was queued");move.stamp=fresh.stamp;
            check(c.post(move),"Fresh action not queued");
            auto ended=wait(c,[](const View& v){return v.result&&!v.in_game&&!v.busy;});
            check(ended.outcome=="Winner: Player 1"&&ended.scores.size()==3,"Wrong result view");
            check(c.post(Command{Op::disconnect}),"Disconnect not queued");
            wait(c,[](const View& v){return !v.connected&&!v.busy;});
        }
        server.get();std::cout<<"GUI controller test passed\n";
    } catch(const std::exception& e) {std::cerr<<e.what()<<'\n';return 1;}
}
