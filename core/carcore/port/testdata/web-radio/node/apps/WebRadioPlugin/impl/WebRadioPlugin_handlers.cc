// A stand-in for the car's web radio (s-9421bfa0 step 4): the radio's operations and states, and no sound. What a
// station does is fixed by its name, so that a test can ask for each course of a deed.
#include "impl/model.hh"
#include "lib/WebRadioPlugin.hh"
#include "TimerService.hh"

#include <unistd.h>

#include <chrono>
#include <cstdio>
#include <cstdlib>
#include <cstring>
#include <thread>

namespace system_web_radio {
namespace {

namespace rt = ::theia::runtime;

struct Station { const char* id; const char* name; };
constexpr Station kStations[] = {
    {"paradise", "Radio Paradise"},     // is heard after 0.3 s, and it is told
    {"silent", "Silent FM"},            // gives no sound: stopped after 0.3 s, with the problem
    {"untold", "Untold FM"},            // is heard after 0.3 s, and the event is lost
    {"never", "Never FM"},              // starts, and stays starting
    {"slow", "Slow FM"},                // the handler itself takes 2.5 s, longer than its caller waits
};
constexpr int kCount = sizeof(kStations) / sizeof(kStations[0]);

enum { STOPPED = 1, STARTING = 3, PLAYING = 4 };
enum { NO_SOUND = 3, NO_SUCH_STATION = 14, NOTHING_PLAYS = 15 };
enum { OK = 1, REFUSED = 2, NO_SUCH = 4 };

template <size_t N> void put(char (&to)[N], const std::string& from) { std::snprintf(to, N, "%s", from.c_str()); }

system_ivx_plugin_PluginStamp stamp(const WebRadioPluginState& s) {
    system_ivx_plugin_PluginStamp m{};
    put(m.start, s.start);
    m.revision = s.revision;
    return m;
}

RadioState state_of(const WebRadioPluginState& s) {
    RadioState m{};
    m.has_stamp = true;
    m.stamp = stamp(s);
    m.phase = static_cast<decltype(m.phase)>(s.phase);
    m.problem = static_cast<decltype(m.problem)>(s.problem);
    m.wanted = s.phase != STOPPED;
    if (s.station >= 0) { put(m.station, kStations[s.station].id); put(m.name, kStations[s.station].name); }
    if (s.problem_station >= 0) put(m.problem_station, kStations[s.problem_station].name);
    return m;
}

RadioAnswer answer(int reason, int problem, const WebRadioPluginState& s) {
    RadioAnswer a{};
    a.reason = static_cast<decltype(a.reason)>(reason);
    a.problem = static_cast<decltype(a.problem)>(problem);
    a.has_state = true;
    a.state = state_of(s);
    return a;
}

void tell(WebRadioPluginState& s, bool lost = false) {
    ++s.revision;
    if (!s.nina || lost) return;
    system_ivx_plugin_PluginChanged m{};
    m.plugin = 1;
    m.has_stamp = true;
    m.stamp = stamp(s);
    s.nina->cast_(m);
}

RadioAnswer begin(WebRadioPlugin& self, WebRadioPluginState& s, int station) {
    if (std::strcmp(kStations[station].id, "slow") == 0) std::this_thread::sleep_for(std::chrono::milliseconds(2500));
    s.station = station;
    s.phase = STARTING;
    s.problem = 0;
    s.problem_station = -1;
    ++s.turn;
    tell(s);
    rt::process_timers().send_after(300, self, ("heard " + std::to_string(s.turn)).c_str());
    self.log().info(std::string("called: play ") + kStations[station].name);
    return answer(OK, 0, s);
}

}  // namespace

void WebRadioPlugin::init(WebRadioPluginState& s) {
    s.start = std::to_string(::getpid());
    if (const char* id = std::getenv("WEB_RADIO_PLAYS")) {   // it was playing before Nina came
        for (int i = 0; i < kCount; ++i)
            if (std::strcmp(kStations[i].id, id) == 0) { s.station = i; s.phase = PLAYING; }
    }
    rt::post_info(*this, "look");
}

void WebRadioPlugin::handle_info(const char* info, WebRadioPluginState& s) {
    if (std::strncmp(info, "down:", 5) == 0) {
        log().info("Nina is gone");
        s.nina.reset();
        return;
    }
    if (std::strcmp(info, "look") == 0) {
        rt::process_timers().send_after(200, *this, "look");
        if (s.nina) return;
        auto nina = std::make_unique<netgraph::NinaAgentRef>();
        if (!nina->connect(50)) return;
        system_ivx_plugin_PluginAttach a{};
        const char* model = std::getenv("WEB_RADIO_MODEL_SAID");
        const char* name = std::getenv("WEB_RADIO_NAME_SAID");
        a.plugin = 1;
        put(a.name, name ? name : "web-radio");
        put(a.start, s.start);
        put(a.version, "0.1.0");
        put(a.model, model ? model : WEB_RADIO_MODEL);
        auto r = rt::call<system_ivx_plugin_PluginAttached>(*nina, a, 0, 500);
        if (r.tag != rt::CallTag::Reply) return;
        log().info("attached to Nina: reason " + std::to_string(static_cast<int>(r.reply.reason)));
        s.nina = std::move(nina);
        s.nina->monitor(*this);
        return;
    }
    int turn = 0;
    if (std::sscanf(info, "heard %d", &turn) != 1 || turn != s.turn) return;
    const std::string id = kStations[s.station].id;
    if (id == "never") return;
    if (id == "silent") {
        s.phase = STOPPED;
        s.problem = NO_SOUND;
        s.problem_station = s.station;
        s.station = -1;
    } else {
        s.phase = PLAYING;
    }
    tell(s, id == "untold");
}

RadioState WebRadioPlugin::handle_call(const RadioNow&, WebRadioPluginState& s) {
    log().info("called: now");
    return state_of(s);
}

RadioStations WebRadioPlugin::handle_call(const RadioList&, WebRadioPluginState& s) {
    RadioStations m{};
    m.has_stamp = true;
    m.stamp = stamp(s);
    for (const auto& x : kStations) {
        auto& to = m.stations[m.stations_count++];
        put(to.station, x.id);
        put(to.name, x.name);
        put(to.genre, "test");
    }
    return m;
}

RadioAnswer WebRadioPlugin::handle_call(const RadioPlay& q, WebRadioPluginState& s) {
    for (int i = 0; i < kCount; ++i)
        if (std::strcmp(q.station, kStations[i].id) == 0 || std::strcmp(q.station, kStations[i].name) == 0)
            return begin(*this, s, i);
    log().info(std::string("called: play, no such station ") + q.station);
    return answer(NO_SUCH, NO_SUCH_STATION, s);
}

RadioAnswer WebRadioPlugin::handle_call(const RadioNext&, WebRadioPluginState& s) {
    return begin(*this, s, s.station < 0 ? 0 : (s.station + 1) % kCount);
}

RadioAnswer WebRadioPlugin::handle_call(const RadioStop&, WebRadioPluginState& s) {
    log().info("called: stop");
    if (s.phase == STOPPED) return answer(REFUSED, NOTHING_PLAYS, s);
    ++s.turn;
    s.phase = STOPPED;
    s.station = -1;
    s.problem = 0;
    tell(s);
    return answer(OK, 0, s);
}

}  // namespace system_web_radio
