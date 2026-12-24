# nina-qt: her screens as a Qt/QML view (nina-live docs/design/qt-view.md). A view only: her core is the presenter; this
# draws what her panel's panel.v1 says (proto/panel.proto, a copy of fsttm-live's) and sends what the person did.
#
#   cmake -S qt -B build -DCMAKE_PREFIX_PATH=/path/to/qt6 && cmake --build build && ctest --test-dir build
#
# Options: NINA_QT_GRPC (the gRPC port, QtGrpc; on when Qt has it), NINA_QT_PROBE (the test probe, on only with the
# environment's NINA_QT_PROBE=127.0.0.1:PORT; a release build turns it off), FSTTM_LIVE_DIR (a checkout of fsttm-live:
# its panel.proto checked equal to the copy here).
cmake_minimum_required(VERSION 3.25)
project(nina-qt VERSION 0.1.0 LANGUAGES CXX)
include(GNUInstallDirs)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)

option(NINA_QT_GRPC "the panel.v1 gRPC port (QtGrpc)" ON)
option(NINA_QT_GOOGLE "her Google setup in her window (Qt NetworkAuth): the desktop's, a profile's" ON)
option(NINA_QT_PROBE "the test probe (on only with NINA_QT_PROBE set): OFF in a release build" ON)
# NINA_QT_CAR: her car panel only (ivx's System UI hosts CarPanel, 370x336): the module Nina as a shared QML module to
# install (port, Presenter, Screen, her face and chat, her catalog), and nina-car (CarPanel by itself, a render); no
# profiles, no senses, no core launcher, no probe, no window (Main, Picker), no nina-qt
option(NINA_QT_CAR "her car panel only: the module Nina shared and installed, nina-car; no desktop parts" OFF)
if(NINA_QT_CAR)
  set(NINA_QT_PROBE OFF)
endif()
set(FSTTM_LIVE_DIR "" CACHE PATH "a checkout of fsttm-live: its api/panel/v1/panel.proto must equal proto/panel.proto")
# her faces, scenes and icons: assets/ (taken from nina-kiosk ha-ui/www/nina with their history)
set(NINA_ASSETS_DIR "${CMAKE_CURRENT_SOURCE_DIR}/../assets" CACHE PATH "her faces and scenes (personas/, scenes/, nina-icons.js)")

find_package(Qt6 6.8 REQUIRED COMPONENTS Core Gui Network Qml Quick QuickControls2 Svg ShaderTools Test QuickTest)
if(NINA_QT_GRPC)
  find_package(Qt6 6.8 COMPONENTS Protobuf ProtobufWellKnownTypes Grpc)
  if(NOT Qt6Grpc_FOUND OR NOT Qt6ProtobufWellKnownTypes_FOUND)
    message(WARNING "QtGrpc not found: built without the gRPC port (the app runs only with --fake)")
    set(NINA_QT_GRPC OFF)
  endif()
endif()
if(NINA_QT_GOOGLE AND NOT NINA_QT_CAR)
  find_package(Qt6 6.8 COMPONENTS NetworkAuth)
  if(NOT Qt6NetworkAuth_FOUND)
    message(WARNING "Qt NetworkAuth not found: built without her Google setup in her window (her panel's page instead)")
    set(NINA_QT_GOOGLE OFF)
  endif()
else()
  set(NINA_QT_GOOGLE OFF)
endif()
# Google's pages in her own window (a car has no browser; the user, 2026-12-24): with Qt WebEngine, else the browser
set(NINA_QT_WEBENGINE OFF)
if(NINA_QT_GOOGLE)
  find_package(Qt6 6.8 COMPONENTS WebEngineQuick)
  if(Qt6WebEngineQuick_FOUND)
    set(NINA_QT_WEBENGINE ON)
  else()
    message(STATUS "Qt WebEngine not found: Google's sign-in opens in the browser")
  endif()
endif()
qt_standard_project_setup(REQUIRES 6.8)
qt_policy(SET QTP0004 NEW)

# the proto's int64 fields, by name: protojson writes them as strings, the port reads them back as numbers (port.cpp)
file(STRINGS proto/panel.proto INT64_LINES REGEX "^[ \t]*(optional[ \t]+|repeated[ \t]+)?(u|s|sfixed|fixed)?int64[ \t]+[a-z_]+[ \t]*=")
set(INT64_NAMES "")
foreach(l IN LISTS INT64_LINES)
  string(REGEX REPLACE "^[ \t]*(optional[ \t]+|repeated[ \t]+)?(u|s|sfixed|fixed)?int64[ \t]+([a-z_]+).*" "\\3" n "${l}")
  string(APPEND INT64_NAMES "\"${n}\", ")
endforeach()
configure_file(src/int64names.h.in ${CMAKE_CURRENT_BINARY_DIR}/int64names.h @ONLY)

# what an executable links: the module with its plugin, linked in (a static module); shared (the car's), the backing
# library alone, its plugin loaded from the QML import path
set(NINA_LINK ninaview ninaviewplugin)
if(NINA_QT_CAR)
  set(NINA_LINK ninaview)
endif()
# the desktop's parts (profiles and their windows, her face's senses) and windows: not in the car's build
set(_nina_desktop_sources src/profiles.h src/profiles.cpp src/instance.h src/instance.cpp src/senses.h src/senses.cpp)
set(_nina_desktop_qml qml/Main.qml qml/Picker.qml)
# her Google setup (GoogleSetup, SetupPage): the desktop's, with Qt NetworkAuth
set(_nina_google_sources "")
set(_nina_google_qml "")
if(NINA_QT_GOOGLE)
  set(_nina_google_sources src/googlefiles.h src/googlefiles.cpp src/googlecloud.h src/googlecloud.cpp
      src/googlesignin.h src/googlesignin.cpp src/googlesetup.h src/googlesetup.cpp)
  set(_nina_google_qml qml/SetupPage.qml)
  if(NINA_QT_WEBENGINE)
    list(APPEND _nina_google_qml qml/SignInView.qml qml/SettingsWeb.qml)
  endif()
endif()
if(NINA_QT_WEBENGINE) # her car cards on Home and opened over it, where her core is the car's (pagehost.h)
  list(APPEND _nina_google_qml qml/CarCard.qml qml/CarPage.qml)
endif()
if(NINA_QT_CAR)
  set(_nina_desktop_sources "")
  set(_nina_desktop_qml "")
  qt_add_library(ninaview SHARED)
  # its users find the module on the QML import path (the build's Nina/, or where it is installed), not linked in
  target_compile_definitions(ninaview PUBLIC NINA_QT_SHARED_MODULE=1)
else()
  qt_add_library(ninaview STATIC)
endif()
set_source_files_properties(qml/Theme.qml PROPERTIES QT_QML_SINGLETON_TYPE TRUE)
qt_add_qml_module(ninaview
  URI Nina
  VERSION 1.0
  RESOURCE_PREFIX /qt/qml
  OUTPUT_DIRECTORY ${CMAKE_CURRENT_BINARY_DIR}/Nina
  SOURCES
    src/port.h src/port.cpp
    src/fakeport.h src/fakeport.cpp
    src/screen.h src/screen.cpp
    src/presenter.h src/presenter.cpp
    src/voicekey.h src/voicekey.cpp
    src/icons.h src/icons.cpp
    ${_nina_desktop_sources}
    ${_nina_google_sources}
  QML_FILES
    qml/Theme.qml
    ${_nina_desktop_qml}
    ${_nina_google_qml}
    qml/CarBar.qml
    qml/CarPanel.qml
    qml/Panel.qml qml/Chat.qml qml/ChoiceCard.qml qml/PanelCard.qml qml/TopBar.qml qml/BarButton.qml qml/FaceView.qml qml/PagesView.qml
    qml/CardFrame.qml
    qml/HeadButton.qml
    qml/HerSwitch.qml
    qml/FocusRing.qml
    qml/Element.qml
    qml/ERow.qml qml/EField.qml qml/ESlider.qml qml/EToggle.qml qml/EChoice.qml qml/ESwitch.qml
    qml/EButton.qml qml/ENote.qml qml/EWarn.qml qml/EHeading.qml qml/EText.qml qml/EList.qml
    qml/EPill.qml qml/EEmpty.qml qml/EImage.qml qml/ECode.qml
    qml/PluginCard.qml
    qml/HomePage.qml
    qml/SettingsPage.qml
    qml/PrefsCard.qml
    qml/Glyphs.qml
    qml/GuestCard.qml
    qml/StageCard.qml
    qml/OnYourPhone.qml
)
# her face's shaders (FaceView: a grid her depth map turns, her frames on it), compiled to .qsb at build
qt_add_shaders(ninaview "ninaview_shaders" PREFIX "/qt/qml/Nina" FILES shaders/face.vert shaders/face.frag)
target_include_directories(ninaview PUBLIC src ${CMAKE_CURRENT_BINARY_DIR})
target_compile_definitions(ninaview PUBLIC NINA_ASSETS_DIR="${NINA_ASSETS_DIR}"
  NINA_PROTO="${CMAKE_CURRENT_SOURCE_DIR}/proto/panel.proto")
target_link_libraries(ninaview PUBLIC Qt6::Core Qt6::Gui Qt6::Network Qt6::Qml Qt6::Quick Qt6::QuickControls2 Qt6::Svg)

if(NINA_QT_GOOGLE)
  target_link_libraries(ninaview PUBLIC Qt6::NetworkAuth)
  target_compile_definitions(ninaview PUBLIC NINA_QT_GOOGLE=1)
  if(NINA_QT_WEBENGINE)
    target_link_libraries(ninaview PUBLIC Qt6::WebEngineQuick)
    target_compile_definitions(ninaview PUBLIC NINA_QT_WEBENGINE=1)
  endif()
endif()

if(NINA_QT_PROBE)
  target_sources(ninaview PRIVATE src/probe.h src/probe.cpp)
  target_compile_definitions(ninaview PUBLIC NINA_QT_PROBE=1)
endif()

if(NINA_QT_GRPC)
  qt_add_protobuf(ninaview PROTO_FILES proto/panel.proto)
  qt_add_grpc(ninaview CLIENT PROTO_FILES proto/panel.proto)
  target_sources(ninaview PRIVATE src/grpcport.h src/grpcport.cpp)
  if(NINA_QT_WEBENGINE) # her car pages at her pages' own door (pagehost.h), where her core is the car's
    qt_add_protobuf(ninaview PROTO_FILES proto/pages.proto)
    qt_add_grpc(ninaview CLIENT PROTO_FILES proto/pages.proto)
    target_sources(ninaview PRIVATE src/pagehost.h src/pagehost.cpp)
  endif()
  if(NOT NINA_QT_CAR)
    target_sources(ninaview PRIVATE src/core.h src/core.cpp) # her core started by the app: the desktop's
  endif()
  target_compile_definitions(ninaview PUBLIC NINA_QT_GRPC=1)
  target_link_libraries(ninaview PUBLIC Qt6::Protobuf Qt6::ProtobufWellKnownTypes Qt6::Grpc)
endif()

if(NOT NINA_QT_CAR)
  qt_add_executable(nina-qt src/main.cpp)
  target_link_libraries(nina-qt PRIVATE ${NINA_LINK})
else()
  # the car's module, installed where the System UI's QML engine finds it (NINA_QML_DIR: its import path, e.g.
  # /usr/lib/qt6/qml): Nina/ with its plugin, qmldir and types; the backing library beside the plugin
  set(NINA_QML_DIR "lib/qt6/qml" CACHE PATH "where the module Nina is installed (a QML import path)")
  install(TARGETS ninaview ninaviewplugin LIBRARY DESTINATION ${NINA_QML_DIR}/Nina)
  install(FILES ${CMAKE_CURRENT_BINARY_DIR}/Nina/qmldir ${CMAKE_CURRENT_BINARY_DIR}/Nina/ninaview.qmltypes
          DESTINATION ${NINA_QML_DIR}/Nina)
  set_target_properties(ninaview PROPERTIES INSTALL_RPATH "$ORIGIN")
  set_target_properties(ninaviewplugin PROPERTIES INSTALL_RPATH "$ORIGIN")
endif()
# nina-car: her car panel by itself (both builds): a look at it, and its render (--shot); with --ivx-control, the IVX
# System UI's persona component (ivx.persona/1) in her own window
qt_add_executable(nina-car src/car.cpp src/ivxcontrol.h src/ivxcontrol.cpp)
target_link_libraries(nina-car PRIVATE ${NINA_LINK})
set(_nina_assets_rel "")
set(_nina_qml_rel "")
if(NINA_QT_CAR)
  # installed, she finds her www and the module beside her binary, wherever the prefix is: paths relative to bin/
  file(RELATIVE_PATH _nina_assets_rel "/${CMAKE_INSTALL_BINDIR}" "/${CMAKE_INSTALL_DATADIR}/nina/www")
  if(IS_ABSOLUTE "${NINA_QML_DIR}")
    set(_nina_qml_rel "${NINA_QML_DIR}")
  else()
    file(RELATIVE_PATH _nina_qml_rel "/${CMAKE_INSTALL_BINDIR}" "/${NINA_QML_DIR}")
  endif()
  if(IS_ABSOLUTE "${NINA_QML_DIR}") # the backing library, beside the module's plugin
    set_target_properties(nina-car PROPERTIES INSTALL_RPATH "${NINA_QML_DIR}/Nina")
  else()
    set_target_properties(nina-car PROPERTIES INSTALL_RPATH "$ORIGIN/${_nina_qml_rel}/Nina")
  endif()
  install(TARGETS nina-car RUNTIME DESTINATION ${CMAKE_INSTALL_BINDIR})
  # her www as the car needs it: her personas' faces and her line icons (her tools' scenes: her cards, later IVI Core's)
  install(DIRECTORY ${NINA_ASSETS_DIR}/personas DESTINATION ${CMAKE_INSTALL_DATADIR}/nina/www)
  install(FILES ${NINA_ASSETS_DIR}/nina-icons.js DESTINATION ${CMAKE_INSTALL_DATADIR}/nina/www)
  # her component manifest for the IVX System UI (ivx.persona/1): mandatory, started with L8; exec absolute, written at
  # install time with the prefix installed to (cmake --install --prefix /usr: /usr/bin/nina-car; DESTDIR not in it)
  set(NINA_IVX_GRPC "127.0.0.1:8771" CACHE STRING "her panel's gRPC in the car, in her manifest's env (NINA_GRPC)")
  install(CODE "
    set(PROJECT_VERSION \"${PROJECT_VERSION}\")
    set(NINA_IVX_GRPC \"${NINA_IVX_GRPC}\")
    if(IS_ABSOLUTE \"${CMAKE_INSTALL_BINDIR}\")
      set(NINA_IVX_EXEC \"${CMAKE_INSTALL_BINDIR}/nina-car\")
    else()
      set(NINA_IVX_EXEC \"\${CMAKE_INSTALL_PREFIX}/${CMAKE_INSTALL_BINDIR}/nina-car\")
    endif()
    configure_file(\"${CMAKE_CURRENT_SOURCE_DIR}/ivx/nina.json.in\" \"${CMAKE_CURRENT_BINARY_DIR}/ivx/nina.json\" @ONLY)
  ")
  install(FILES ${CMAKE_CURRENT_BINARY_DIR}/ivx/nina.json DESTINATION ${CMAKE_INSTALL_DATADIR}/ivx/components)
endif()
target_compile_definitions(nina-car PRIVATE NINA_ASSETS_REL="${_nina_assets_rel}" NINA_QML_REL="${_nina_qml_rel}")


# tests (ctest): the port's reading, the screen record's rules, the catalog and a plugin's card in QML; offscreen
enable_testing()
set(TEST_ENV "QT_QPA_PLATFORM=offscreen;QT_QUICK_BACKEND=software")
set(_nina_unit_tests port screen senses voicekey)
if(NINA_QT_CAR)
  set(_nina_unit_tests port screen voicekey)
endif()
foreach(t IN LISTS _nina_unit_tests)
  qt_add_executable(tst_${t} tests/tst_${t}.cpp)
  target_link_libraries(tst_${t} PRIVATE ${NINA_LINK} Qt6::Test)
  target_compile_definitions(tst_${t} PRIVATE FIXTURES="${CMAKE_CURRENT_SOURCE_DIR}/tests/fixtures"
    FSTTM_LIVE_DIR="${FSTTM_LIVE_DIR}")
  add_test(NAME ${t} COMMAND tst_${t})
  set_tests_properties(${t} PROPERTIES ENVIRONMENT "${TEST_ENV}")
endforeach()
# nina-car --ivx-control as the IVX System UI drives it: the real binary, her panel faked
qt_add_executable(tst_ivx tests/tst_ivx.cpp)
target_link_libraries(tst_ivx PRIVATE Qt6::Test)
target_compile_definitions(tst_ivx PRIVATE NINA_CAR="$<TARGET_FILE:nina-car>"
  FIXTURES="${CMAKE_CURRENT_SOURCE_DIR}/tests/fixtures")
add_dependencies(tst_ivx nina-car)
add_test(NAME ivx COMMAND tst_ivx)
set_tests_properties(ivx PROPERTIES ENVIRONMENT "${TEST_ENV}")
# IvxControl's nopos (under Wayland: "-" for x and y), in process
qt_add_executable(tst_ivxnopos tests/tst_ivxnopos.cpp src/ivxcontrol.h src/ivxcontrol.cpp)
target_include_directories(tst_ivxnopos PRIVATE src)
target_link_libraries(tst_ivxnopos PRIVATE Qt6::Quick Qt6::Test)
add_test(NAME ivxnopos COMMAND tst_ivxnopos)
set_tests_properties(ivxnopos PROPERTIES ENVIRONMENT "${TEST_ENV}")
qt_add_executable(tst_qml tests/tst_qml.cpp)
target_link_libraries(tst_qml PRIVATE ${NINA_LINK} Qt6::QuickTest)
target_compile_definitions(tst_qml PRIVATE QUICK_TEST_SOURCE_DIR="${CMAKE_CURRENT_SOURCE_DIR}/tests"
  FIXTURES="${CMAKE_CURRENT_SOURCE_DIR}/tests/fixtures")
add_test(NAME qml COMMAND tst_qml)
set_tests_properties(qml PROPERTIES ENVIRONMENT "${TEST_ENV}")

# the typed messages read and written as protojson by the gRPC port: fsttm-live's fixtures, typed and back, the same
if(NINA_QT_GRPC)
  qt_add_executable(tst_grpcjson tests/tst_grpcjson.cpp)
  target_link_libraries(tst_grpcjson PRIVATE ${NINA_LINK} Qt6::Test)
  target_compile_definitions(tst_grpcjson PRIVATE FIXTURES="${CMAKE_CURRENT_SOURCE_DIR}/tests/fixtures")
  if(NINA_QT_CAR) # the core launcher is the desktop's: its test brings it along
    target_sources(tst_grpcjson PRIVATE src/core.h src/core.cpp)
  endif()
  add_test(NAME grpcjson COMMAND tst_grpcjson)
  set_tests_properties(grpcjson PROPERTIES ENVIRONMENT "${TEST_ENV}")
endif()
# her Google setup: the sign-in (PKCE, its state), her projects and keys, her files, against a fake Google
if(NINA_QT_GOOGLE)
  qt_add_executable(tst_google tests/tst_google.cpp)
  target_link_libraries(tst_google PRIVATE ${NINA_LINK} Qt6::Test)
  add_test(NAME google COMMAND tst_google)
  set_tests_properties(google PROPERTIES ENVIRONMENT "${TEST_ENV}")
  add_test(NAME qml_setup COMMAND tst_qml -input ${CMAKE_CURRENT_SOURCE_DIR}/tests-desktop) # not under tests/: tst_qml reads tests/ and its folders, the car's too
  set_tests_properties(qml_setup PROPERTIES ENVIRONMENT "${TEST_ENV}")
endif()
# her gRPC port reconnecting to a core come back on the same socket: fsttm-live's panel-bridge as the core (built from
# FSTTM_LIVE_DIR with Go; without them the test says it is skipped)
if(NINA_QT_GRPC)
  set(_nina_bridge "")
  find_program(GO_EXECUTABLE go)
  if(FSTTM_LIVE_DIR AND GO_EXECUTABLE)
    set(_nina_bridge "${CMAKE_CURRENT_BINARY_DIR}/panel-bridge")
    add_custom_command(OUTPUT "${_nina_bridge}"
      COMMAND ${CMAKE_COMMAND} -E env GOWORK=off ${GO_EXECUTABLE} build -tags grpc -o "${_nina_bridge}" ./cmd/panel-bridge
      WORKING_DIRECTORY "${FSTTM_LIVE_DIR}" COMMENT "fsttm-live's panel-bridge (tst_reconnect's core)" VERBATIM)
    add_custom_target(panel_bridge ALL DEPENDS "${_nina_bridge}")
  endif()
  qt_add_executable(tst_reconnect tests/tst_reconnect.cpp)
  target_link_libraries(tst_reconnect PRIVATE ${NINA_LINK} Qt6::Test)
  target_compile_definitions(tst_reconnect PRIVATE PANEL_BRIDGE="${_nina_bridge}")
  if(NINA_QT_CAR) # the core launcher is the desktop's: its test brings it along, as grpcjson's does
    target_sources(tst_reconnect PRIVATE src/core.h src/core.cpp)
  endif()
  add_test(NAME reconnect COMMAND tst_reconnect)
  set_tests_properties(reconnect PROPERTIES ENVIRONMENT "${TEST_ENV}" TIMEOUT 120)
endif()
if(NINA_QT_GRPC AND NOT NINA_QT_CAR)
  qt_add_executable(tst_profiles tests/tst_profiles.cpp)
  target_link_libraries(tst_profiles PRIVATE ${NINA_LINK} Qt6::Test)
  add_test(NAME profiles COMMAND tst_profiles)
  set_tests_properties(profiles PROPERTIES ENVIRONMENT "${TEST_ENV}")
endif()

# A static Qt (one binary to hand out, no Qt beside it): a static app holds only the plugins it imports, and Qt's
# default is the one platform it was configured for. Every executable here gets X11 and Wayland (a GNOME desktop,
# either session), offscreen (the tests, a headless run), and the image, icon, input and theme plugins her screens use.
get_target_property(_nina_qt_core_type Qt6::Core TYPE)
if(_nina_qt_core_type STREQUAL "STATIC_LIBRARY")
  set(_nina_qt_plugins
    Qt6::QXcbIntegrationPlugin Qt6::QXcbGlxIntegrationPlugin Qt6::QXcbEglIntegrationPlugin
    Qt6::QWaylandIntegrationPlugin Qt6::QWaylandXdgShellIntegrationPlugin Qt6::QWaylandEglClientBufferPlugin
    Qt6::QWaylandBradientDecorationPlugin
    Qt6::QOffscreenIntegrationPlugin Qt6::QMinimalIntegrationPlugin
    Qt6::QSvgPlugin Qt6::QSvgIconPlugin Qt6::QJpegPlugin Qt6::QGifPlugin Qt6::QWebpPlugin
    Qt6::QComposePlatformInputContextPlugin Qt6::QIbusPlatformInputContextPlugin Qt6::QXdgDesktopPortalThemePlugin)
  get_property(_nina_qt_targets DIRECTORY PROPERTY BUILDSYSTEM_TARGETS)
  foreach(t IN LISTS _nina_qt_targets)
    get_target_property(_type ${t} TYPE)
    if(_type STREQUAL "EXECUTABLE")
      qt_import_plugins(${t} INCLUDE ${_nina_qt_plugins})
    endif()
  endforeach()
endif()
