#include "controller.hpp"
#include <raylib.h>
#include <algorithm>
#include <cmath>
#include <iostream>
#include <string>
#include <string_view>

namespace {
using namespace ram::gui;
constexpr int width = 1280, height = 720;
constexpr Color bg{16, 23, 31, 255}, panel{28, 39, 51, 255}, inset{21, 30, 40, 255},
    line{63, 81, 99, 255}, ink{236, 241, 246, 255}, muted{168, 183, 199, 255},
    blue{105, 169, 224, 255}, accent{43, 100, 153, 255}, green{132, 220, 166, 255},
    red{247, 153, 150, 255}, paper{246, 247, 249, 255}, dark{24, 32, 43, 255};
Rectangle rect(float x, float y, float w, float h) { return {x, y, w, h}; }
struct Ui {
    Font font{};
    bool owns_font = false;
    Vector2 mouse{};
    bool clicked = false;
    std::string host = "127.0.0.1", port = "8080", name = "Player", token;
    bool browse = false, confirm_leave = false;
    int focus = -1, room_page = 0, lobby_page = 0, action_page = 0;
    Selection selected;
    std::string last_session;
    void load_font() {
        font = GetFontDefault();
        // Use an installed sans-serif font when available; no shipped font assets.
        for (const char* path : {"C:/Windows/Fonts/segoeui.ttf", "/usr/share/fonts/truetype/dejavu/DejaVuSans.ttf",
                                "/System/Library/Fonts/Supplemental/Arial.ttf"}) {
            if (!FileExists(path)) continue;
            Font f = LoadFontEx(path, 96, nullptr, 0);
            if (f.texture.id && f.texture.id != font.texture.id) {
                font = f; owns_font = true; SetTextureFilter(font.texture, TEXTURE_FILTER_BILINEAR); break;
            }
        }
    }
    ~Ui() { if (owns_font) UnloadFont(font); }
    float measure(const std::string& s, int size) { return MeasureTextEx(font, s.c_str(), float(size), 1).x; }
    void text(const std::string& s, float x, float y, int size = 20, Color color = ink) {
        DrawTextEx(font, s.c_str(), {x, y}, float(size), 1, color);
    }
    // Clip text in a way that never splits a UTF-8 continuation byte.
    std::string fit(std::string s, float max_width, int size) {
        if (measure(s, size) <= max_width) return s;
        while (!s.empty() && measure(s + "...", size) > max_width) {
            auto n = s.size() - 1;
            while (n > 0 && (static_cast<unsigned char>(s[n]) & 0xc0) == 0x80) --n;
            s.resize(n);
        }
        return s + "...";
    }
    void fitted(const std::string& s, float x, float y, float w, int size = 20, Color color = ink) {
        text(fit(s, w, size), x, y, size, color);
    }
    void box(Rectangle r, Color fill = panel, Color border = line, int thickness = 1) {
        DrawRectangleRec(r, fill);
        DrawRectangleLinesEx(r, float(thickness), border);
    }
    bool hit(Rectangle r) const { return CheckCollisionPointRec(mouse, r); }
    bool button(Rectangle r, const std::string& label, bool enabled = true, bool primary = false) {
        const bool hover = enabled && hit(r);
        Color fill = !enabled ? inset : primary ? (hover ? Color{56, 121, 176, 255} : accent)
                                                        : (hover ? Color{44, 61, 78, 255} : panel);
        box(r, fill, enabled && primary ? blue : line);
        int size = 20;
        while (size > 16 && measure(label, size) > r.width - 18) --size;
        const auto s = fit(label, r.width - 18, size);
        text(s, r.x + (r.width - measure(s, size)) / 2, r.y + (r.height - size) / 2, size,
             enabled ? ink : muted);
        if (hover && clicked) { clicked = false; return true; }
        return false;
    }
    void field(int id, Rectangle r, std::string& value, const char* label, bool enabled, size_t max) {
        text(label, r.x, r.y - 23, 17, muted);
        if (enabled && clicked && hit(r)) { focus = id; clicked = false; }
        box(r, inset, enabled && focus == id ? blue : line, focus == id ? 2 : 1);
        std::string visible = value;
        while (!visible.empty() && measure(visible, 20) > r.width - 24) visible.erase(0, 1);
        text(visible + (enabled && focus == id && std::fmod(GetTime(), 1.0) < .5 ? "|" : ""),
             r.x + 10, r.y + 10, 20, enabled ? ink : muted);
        if (!enabled || focus != id) return;
        if (IsKeyPressed(KEY_BACKSPACE) && !value.empty()) value.pop_back();
        if ((IsKeyDown(KEY_LEFT_CONTROL) || IsKeyDown(KEY_RIGHT_CONTROL)) && IsKeyPressed(KEY_V)) {
            if (const char* paste = GetClipboardText())
                for (; *paste && value.size() < max; ++paste)
                    if (*paste >= 32 && *paste <= 126) value += *paste;
        }
        if ((IsKeyDown(KEY_LEFT_CONTROL) || IsKeyDown(KEY_RIGHT_CONTROL)) && IsKeyPressed(KEY_A)) value.clear();
        for (int c; (c = GetCharPressed()) != 0;)
            if (c >= 32 && c <= 126 && value.size() < max) value += char(c);
    }
    void command(Controller& c, Op op) { c.post(Command{op}); }
    void action(Controller& c, const View& v, std::size_t i) {
        Command q{Op::action}; q.stamp = v.stamp; q.index = i; c.post(std::move(q));
    }
    void join(Controller& c, const std::string& id) { Command q{Op::join}; q.id = id; c.post(std::move(q)); }
    void header(const View& v) {
        text("GO FISH", 24, 17, 31); text("RAMServer", 180, 27, 17, muted);
        text(v.connected ? "CONNECTED" : "OFFLINE", 1090, 24, 18, v.connected ? green : muted);
        DrawLine(24, 60, 1256, 60, line);
    }
    void footer(const View& v) {
        DrawLine(24, 670, 1256, 670, line);
        if (v.busy) fitted(v.task, 24, 680, 1232, 17, blue);
        else if (!v.error.empty()) fitted(v.error, 24, 680, 1232, 17, red);
        else text("Server-authoritative gameplay  |  Live updates  |  No animations", 24, 680, 17, muted);
    }
    void connection(Controller& c, const View& v) {
        const bool enabled = !v.busy;
        box(rect(300, 102, 680, 485));
        text("Connect to RAMServer", 332, 128, 32);
        text("Enter a TCP host or a ws:// / wss:// URL.", 332, 176, 20, muted);
        field(0, rect(332, 249, 616, 46), host, "Server address", enabled, 250);
        const bool ws = host.starts_with("ws://") || host.starts_with("wss://");
        field(1, rect(332, 329, 150, 46), port, ws ? "Port (in URL)" : "TCP port", enabled && !ws, 5);
        field(2, rect(502, 329, 446, 46), name, "Player name", enabled, 48);
        if (enabled && IsKeyPressed(KEY_TAB)) focus = focus == 0 && ws ? 2 : (focus + 1) % 3;
        const bool valid = enabled && !host.empty() && !name.empty() && (ws || (number(port) > 0 && number(port) <= 65535));
        if (button(rect(332, 414, 616, 52), v.busy ? "Connecting..." : "Connect", valid, true) ||
            (valid && IsKeyPressed(KEY_ENTER))) {
            Command q{Op::connect}; q.host = host; q.port = ws ? "" : port; q.name = name;
            c.post(std::move(q)); focus = -1; browse = false;
        }
        if (button(rect(332, 489, 290, 44), "Local server", enabled)) { host = "127.0.0.1"; port = "8080"; }
        if (button(rect(638, 489, 310, 44), "Staging server", enabled))
            host = "wss://ramserver-core-staging-80752473398.us-east5.run.app/connect";
        text("Tab switches fields. Ctrl+V pastes text.", 332, 548, 17, muted);
    }
    void menu(Controller& c, const View& v) {
        const bool enabled = !v.busy;
        text(browse ? "Public sessions" : "Play Go Fish", 24, 82, 32);
        if (button(rect(1080, 78, 176, 44), "Disconnect", enabled)) command(c, Op::disconnect);
        if (!browse) {
            box(rect(24, 140, 600, 492)); box(rect(648, 140, 608, 492));
            text("Find a game", 48, 165, 25); text("Create or join", 672, 165, 25);
            if (button(rect(48, 216, 552, 64), "Quick match", enabled, true)) command(c, Op::quick_match);
            if (button(rect(48, 298, 552, 64), "Browse public sessions", enabled)) { browse = true; room_page = 0; command(c, Op::browse); }
            text("Quick match lets the server choose a session.", 48, 391, 19, muted);
            if (button(rect(672, 216, 560, 58), "Create public session", enabled)) command(c, Op::create_public);
            if (button(rect(672, 290, 560, 58), "Create private session", enabled)) command(c, Op::create_private);
            field(3, rect(672, 408, 560, 46), token, "Session ID or join token", enabled, 128);
            if (button(rect(672, 470, 560, 54), "Join session", enabled && !token.empty(), true) ||
                (enabled && focus == 3 && !token.empty() && IsKeyPressed(KEY_ENTER))) join(c, token);
        } else {
            if (button(rect(24, 132, 140, 42), "Back", enabled)) browse = false;
            if (button(rect(180, 132, 160, 42), "Refresh list", enabled)) command(c, Op::browse);
            constexpr int per = 5;
            const int pages = std::max(1, (int(v.rooms.size()) + per - 1) / per);
            room_page = std::clamp(room_page, 0, pages - 1);
            text(std::to_string(v.rooms.size()) + " public sessions", 370, 143, 19, muted);
            if (v.rooms.empty()) text(v.busy ? "Loading..." : "No public sessions. Create one or quick match.", 40, 220, 22);
            for (int i = room_page * per; i < std::min(int(v.rooms.size()), (room_page + 1) * per); ++i) {
                const auto& r = v.rooms[i]; float y = 190 + float(i % per) * 83;
                box(rect(24, y, 1232, 72));
                fitted(r.names.empty() ? r.id : r.names, 42, y + 10, 780, 22);
                fitted(r.status + "  |  " + std::to_string(r.members) + " members  |  " + r.id, 42, y + 40, 950, 16, muted);
                if (button(rect(1082, y + 14, 154, 44), r.joinable ? "Join" : "Unavailable", enabled && r.joinable, true)) join(c, r.id);
            }
            if (button(rect(24, 614, 110, 40), "Previous", enabled && room_page > 0)) --room_page;
            text("Page " + std::to_string(room_page + 1) + " / " + std::to_string(pages), 150, 625, 18, muted);
            if (button(rect(310, 614, 110, 40), "Next", enabled && room_page + 1 < pages)) ++room_page;
        }
    }
    void lobby(Controller& c, const View& v) {
        bool enabled = !v.busy;
        text(v.result ? "Match complete" : "Session lobby", 24, 82, 32);
        if (button(rect(1090, 78, 166, 44), "Leave", enabled)) command(c, Op::leave);
        box(rect(24, 140, 740, 500)); box(rect(788, 140, 468, 500));
        text("Players", 44, 159, 24);
        const int per = 6, pages = std::max(1, (int(v.players.size()) + per - 1) / per);
        lobby_page = std::clamp(lobby_page, 0, pages - 1);
        for (int i = lobby_page * per; i < std::min(int(v.players.size()), (lobby_page + 1) * per); ++i) {
            const auto& p = v.players[i]; float y = 202 + float(i % per) * 60;
            box(rect(44, y, 700, 52), inset);
            fitted(p.name + (p.self ? " (you)" : "") + (p.owner ? " [owner]" : ""), 56, y + 8, 420, 20);
            text(p.role, 56, y + 30, 16, muted);
            text(!p.connected ? "Offline" : p.role == "spectator" ? "Spectator" : p.ready ? "Ready" : "Not ready",
                 565, y + 17, 19, p.connected && p.ready ? green : muted);
        }
        if (pages > 1) {
            if (button(rect(44, 580, 118, 40), "Previous", lobby_page > 0)) --lobby_page;
            text(std::to_string(lobby_page + 1) + " / " + std::to_string(pages), 182, 591, 18, muted);
            if (button(rect(260, 580, 100, 40), "Next", lobby_page + 1 < pages)) ++lobby_page;
        }
        text("Join token", 808, 161, 18, muted);
        fitted(v.token.empty() ? "(use session ID)" : v.token, 808, 189, 420, 32);
        if (button(rect(808, 238, 428, 43), "Copy join token / ID", !v.stamp.session.empty()))
            SetClipboardText((v.token.empty() ? v.stamp.session : v.token).c_str());
        if (v.result) {
            fitted(v.outcome, 808, 306, 428, 23, green);
            fitted(v.reason, 808, 335, 428, 16, muted);
            for (int i = 0; i < std::min(6, int(v.scores.size())); ++i) {
                const auto& p = v.scores[i];
                fitted(p.name + "  |  Books: " + p.books, 808, 369 + float(i)*25, 428, 17);
            }
        } else {
            text("3-6 playing participants required.", 808, 310, 19);
            text("The match starts automatically", 808, 340, 19);
            text("when everyone is ready.", 808, 366, 19, muted);
        }
        const bool ready_enabled = enabled && v.waiting && !v.spectator;
        if (button(rect(808, 548, 428, 54), v.spectator ? "Spectating" : v.ready ? "Cancel readiness" : v.result ? "Ready for rematch" : "Ready", ready_enabled, !v.ready))
            command(c, v.ready ? Op::unready : Op::ready);
    }
    void suit(char s, float x, float y, float r) {
        Color c = s == 'H' || s == 'D' ? Color{178, 36, 54, 255} : dark;
        auto triangle = [&](Vector2 a, Vector2 b, Vector2 d) {
            // Raylib requires counterclockwise winding in screen space.
            float cross = (b.x-a.x)*(d.y-a.y)-(b.y-a.y)*(d.x-a.x);
            if (cross > 0) std::swap(b,d);
            DrawTriangle(a,b,d,c);
        };
        if (s == 'D') {
            triangle({x,y-r},{x+r*.68f,y},{x,y+r}); triangle({x,y-r},{x,y+r},{x-r*.68f,y});
        } else if (s == 'H') {
            DrawCircleV({x-r*.43f,y-r*.25f},r*.55f,c); DrawCircleV({x+r*.43f,y-r*.25f},r*.55f,c);
            triangle({x-r*.95f,y-r*.22f},{x+r*.95f,y-r*.22f},{x,y+r});
        } else if (s == 'S') {
            DrawCircleV({x-r*.43f,y+r*.18f},r*.52f,c); DrawCircleV({x+r*.43f,y+r*.18f},r*.52f,c);
            triangle({x,y-r},{x-r*.94f,y+r*.3f},{x+r*.94f,y+r*.3f});
            triangle({x,y+r*.1f},{x-r*.4f,y+r},{x+r*.4f,y+r});
        } else {
            DrawCircleV({x,y-r*.48f},r*.48f,c); DrawCircleV({x-r*.5f,y+r*.15f},r*.48f,c);
            DrawCircleV({x+r*.5f,y+r*.15f},r*.48f,c);
            triangle({x,y},{x-r*.4f,y+r},{x+r*.4f,y+r});
        }
    }
    void game(Controller& c, const View& v) {
        bool enabled = !v.busy && v.my_action && v.actions_loaded && !v.result;
        const std::string title = v.my_action ? "YOUR ACTION" : "Waiting for " + v.actor;
        fitted(title, 24, 77, 820, 28, v.my_action ? green : ink);
        text("Turn " + v.turn, 874, 86, 19, muted);
        if (button(rect(1090, 74, 166, 44), "Leave game", !v.busy)) confirm_leave = true;
        const int n = std::max(1, int(v.players.size()));
        const float w = (1232 - float(n-1)*10) / float(n);
        for (int i = 0; i < int(v.players.size()); ++i) {
            const auto& p = v.players[i];
            Rectangle r = rect(24 + float(i)*(w+10), 132, w, 125);
            const bool selectable = enabled && std::any_of(v.actions.begin(),v.actions.end(),[&](const Action& a){return a.target == p.slot && visual_request(v,a);});
            bool chosen = selected.target == p.slot && selectable;
            box(r, chosen ? Color{36, 62, 84, 255} : panel, chosen ? blue : p.active ? green : line, chosen || p.active ? 3 : 1);
            fitted(p.name + (p.self ? " (you)" : ""), r.x+10,r.y+10,w-20,20);
            text(p.count < 0 ? "? cards" : std::to_string(p.count)+" cards",r.x+10,r.y+39,21);
            fitted("Books: " + p.books,r.x+10,r.y+68,w-20,16,muted);
            text(p.active ? "TO ACT" : chosen ? "SELECTED" : selectable ? "Select opponent" : !p.connected && !p.id.empty() ? "Offline" : "",r.x+10,r.y+98,15,p.active?green:chosen?blue:muted);
            if (selectable && clicked && hit(r)) { selected.target = p.slot; clicked = false; }
        }
        box(rect(24, 273, 178, 174));
        text("DRAW PILE", 40, 290, 16, muted);
        for (int i = 0; i < 3; ++i) box(rect(52+float(i)*5,321+float(i)*4,50,65), accent, blue);
        text(v.pool, 121, 339, 31); text("cards", 121, 373, 16, muted);
        for (const auto& a : v.actions) if (a.text == "Draw a card from the pool") {
            if (button(rect(36,399,154,36), "Draw", enabled, true)) action(c,v,a.index);
        }
        box(rect(218, 273, 500, 174));
        text("ACTIVITY / OBSERVED STATE", 232, 290, 16, muted);
        for (int i=0; i<std::min(4,int(v.activity.size())); ++i)
            fitted(v.activity[i],232,320+float(i)*27,470,17,i==0?ink:muted);
        box(rect(734,273,522,174));
        text("AVAILABLE ACTIONS",750,290,16,muted);
        std::vector<Action> other;
        for (const auto& a : v.actions) if (!visual_request(v,a)) other.push_back(a);
        bool requests = std::any_of(v.actions.begin(),v.actions.end(),[&](const Action& a){return visual_request(v,a);});
        if (requests) {
            auto index = selected.request(v);
            std::string label = "Select rank + opponent";
            if (index) for (const auto& a : v.actions) if (a.index == *index) label = action_label(v, a);
            if (button(rect(750,316,490,41),label,enabled&&index.has_value(),true) ||
                (enabled && index && IsKeyPressed(KEY_ENTER))) action(c,v,*index);
        }
        const int per = requests ? 1 : 2;
        const int pages = std::max(1,(int(other.size())+per-1)/per);
        action_page = std::clamp(action_page,0,pages-1);
        float y = requests ? 363 : 316;
        for (int i=action_page*per;i<std::min(int(other.size()),(action_page+1)*per);++i) {
            std::string label = action_label(v, other[i]);
            if (label.starts_with("Send the requested ")) {
                label.replace(0, 19, "Give ");
                auto suffix = label.find(", and draw one card from the pool");
                if (suffix != label.npos) label.replace(suffix, label.size()-suffix, " + draw");
            }
            if (button(rect(750,y+float(i%per)*47,490,41),label,enabled,!requests&&i==0)) action(c,v,other[i].index);
        }
        if (pages > 1) {
            if (button(rect(750,410,100,28),"Prev",action_page>0)) --action_page;
            text(std::to_string(action_page+1)+" / "+std::to_string(pages),872,416,16,muted);
            if (button(rect(1130,410,110,28),"Next",action_page+1<pages)) ++action_page;
        }
        if (!v.my_action) text(v.spectator?"Spectating":"Waiting for the next server update",750,326,20,muted);
        else if (!v.actions_loaded) {
            if (v.busy) text("Loading legal actions...",750,326,20,muted);
            else if (button(rect(750,316,490,46),"Retry legal actions",!v.busy,true)) command(c,Op::retry_actions);
        } else if (v.actions.empty()) text("Server reports no legal actions",750,326,20,red);
        text("YOUR HAND  |  " + std::to_string(v.hand.size()) + " cards",24,465,22);
        fitted("Your books: " + v.self_books,520,468,736,19,green);
        std::vector<int> held;
        for (auto card : v.hand) if (held.empty() || held.back()!=card.rank) held.push_back(card.rank);
        if (held.empty()) text(v.spectator?"Spectators have no hand.":"No cards in hand.",24,522,22,muted);
        const float rw = held.empty()?90:std::min(142.f,(1232-float(held.size()-1)*8)/float(held.size()));
        for (int i=0;i<int(held.size());++i) {
            int rank=held[i]; Rectangle r=rect(24+float(i)*(rw+8),499,rw,152);
            bool selectable=enabled&&std::any_of(v.actions.begin(),v.actions.end(),[&](const Action& a){return a.rank==rank && visual_request(v,a);});
            bool chosen=selectable&&rank==selected.rank;
            box(r,chosen?Color{36,62,84,255}:inset,chosen?blue:line,chosen?3:1);
            text(std::string(ranks[rank]),r.x+9,r.y+7,22,ink);
            int j=0;
            for (auto card:v.hand) if (card.rank==rank) {
                float cw=std::min(50.f,(rw-22)/2), ch=51;
                float x=r.x+8+float(j%2)*(cw+5), cy=r.y+35+float(j/2)*(ch+5);
                box(rect(x,cy,cw,ch),paper,Color{204,213,222,255});
                text(std::string(ranks[rank]),x+4,cy+3,14,card.suit=='H'||card.suit=='D'?Color{178,36,54,255}:dark);
                suit(card.suit,x+cw/2,cy+32,10); ++j;
            }
            if (selectable&&clicked&&hit(r)) { selected.rank=rank; clicked=false; }
        }
        if (enabled && !requests && other.size()==1 && IsKeyPressed(KEY_ENTER)) action(c,v,other[0].index);
    }
    void frame(Controller& c, const View& v) {
        if (selected.stamp != v.stamp) { selected.synchronize(v.stamp); action_page = 0; }
        if (last_session != v.stamp.session) {
            last_session=v.stamp.session; lobby_page=0; focus=-1;
            if (!last_session.empty()) browse=false;
        }
        if (!v.in_game || v.result) confirm_leave=false;
        if (confirm_leave) clicked=false; // modal owns clicks
        header(v);
        if (!v.connected) connection(c,v);
        else if (v.stamp.session.empty()) menu(c,v);
        else if (v.in_game && !v.result) game(c,v);
        else lobby(c,v);
        footer(v);
    }
    // Modal is drawn after the rest of the UI. Enter shortcuts are suppressed by
    // the main loop while a modal is active (the frozen view has busy=true).
    void modal(Controller& c, const View& v, bool click) {
        if (!confirm_leave) return;
        clicked=click;
        DrawRectangle(0,0,width,height,Color{0,0,0,160});
        box(rect(340,230,600,244));
        text("Leave this game?",364,255,28);
        text("Leaving an active match may cause a forfeit.",364,302,20,muted);
        if (button(rect(364,382,260,54),"Cancel") || IsKeyPressed(KEY_ESCAPE)) { confirm_leave=false; return; }
        if (button(rect(648,382,268,54),"Leave",!v.busy,true)) {
            command(c,Op::leave); confirm_leave=false;
        }
    }
};
} // namespace
int main(int argc, char** argv) {
    if (argc > 1 && std::string_view(argv[1]) == "--help") {
        std::cout << "gofish_gui [host] [port] [name]\n           ws[s]://host[:port]/connect [name]\n";
        return 0;
    }
    SetConfigFlags(FLAG_WINDOW_RESIZABLE | FLAG_VSYNC_HINT);
    InitWindow(width,height,"RAMServer - Go Fish");
    if (!IsWindowReady()) return 1;
    SetWindowMinSize(960,540); SetExitKey(KEY_NULL); SetTargetFPS(60);

    {
        Controller controller;
        Ui ui; ui.load_font();
        if (argc>1) ui.host=argv[1];
        bool ws=ui.host.starts_with("ws://")||ui.host.starts_with("wss://");
        if (argc>2) { if(ws) ui.name=argv[2]; else ui.port=argv[2]; }
        if (!ws&&argc>3) ui.name=argv[3];
        for (;;) {
            auto v=controller.view();
            if (WindowShouldClose()) break;
            if (IsKeyPressed(KEY_ESCAPE)&&!ui.confirm_leave) { ui.focus=-1; ui.selected.rank=ui.selected.target=-1; }
            float scale=std::min(float(GetScreenWidth())/width,float(GetScreenHeight())/height);
            if (scale <= 0) { BeginDrawing(); EndDrawing(); continue; }
            float dx=(GetScreenWidth()-width*scale)/2,dy=(GetScreenHeight()-height*scale)/2;
            Vector2 p=GetMousePosition(); ui.mouse={(p.x-dx)/scale,(p.y-dy)/scale};
            bool click=IsMouseButtonPressed(MOUSE_BUTTON_LEFT);
            ui.clicked=click;
            bool was_modal=ui.confirm_leave;
            auto render_view=v; if(was_modal) render_view.busy=true;
            Camera2D camera{};
            camera.offset = {dx, dy};
            camera.target = {0, 0};
            camera.rotation = 0.0f;
            camera.zoom = scale;

            BeginDrawing();
            ClearBackground(bg);

            BeginMode2D(camera);

            ui.frame(controller, render_view);

            // A click which opened the modal must not also activate a modal button.
            ui.modal(controller, v, was_modal && click);

            EndMode2D();
            EndDrawing();
        }
        // The worker owns all network requests. Destruction waits for an in-flight
        // request to finish (or time out), then closes the connection.
    }
    CloseWindow();
    return 0;
}
