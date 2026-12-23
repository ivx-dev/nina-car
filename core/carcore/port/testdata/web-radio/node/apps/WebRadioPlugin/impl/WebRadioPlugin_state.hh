#pragma once
#include "lib/WebRadioPlugin_netgraph.hh"

#include <cstdint>
#include <memory>
#include <string>

namespace system_web_radio {

struct WebRadioPluginState {
    std::string start;                                  // this process
    uint64_t revision = 1;
    int phase = 1;                                      // RADIO_STOPPED
    int station = -1;                                   // index in kStations
    int problem = 0;
    int problem_station = -1;
    int turn = 0;                                       // of play, next and stop: a sound that comes later is of one turn
    std::unique_ptr<netgraph::NinaAgentRef> nina;       // while she is there
};

}  // namespace system_web_radio
