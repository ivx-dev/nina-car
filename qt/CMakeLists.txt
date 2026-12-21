# nina-qt: her screens as a Qt/QML view (nina-live docs/design/qt-view.md). A view only: her core is the presenter; this
# draws what her panel's panel.v1 says (proto/panel.proto, a copy of fsttm-live's) and sends what the person did.
#
#   cmake -S qt -B build -DCMAKE_PREFIX_PATH=/path/to/qt6 && cmake --build build && ctest --test-dir build
#
# Options: NINA_QT_GRPC (the gRPC port, QtGrpc; on when Qt has it), NINA_QT_PROBE (the test probe, on only with the
# environment's NINA_QT_PROBE=127.0.0.1:PORT; a release build turns it off), FSTTM_LIVE_DIR (a checkout of fsttm-live:
# its panel.proto checked equal to the copy here).
cmake_minimum_required(VERSION 3.25)
project(nina-qt VERSION 0.1 LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)

option(NINA_QT_GRPC "the panel.v1 gRPC port (QtGrpc)" ON)
option(NINA_QT_PROBE "the test probe (on only with NINA_QT_PROBE set): OFF in a release build" ON)
set(FSTTM_LIVE_DIR "" CACHE PATH "a checkout of fsttm-live: its api/panel/v1/panel.proto must equal proto/panel.proto")
# her screens' assets (scenes, icons): the web's own tree, not a copy
set(NINA_ASSETS_DIR "${CMAKE_CURRENT_SOURCE_DIR}/../ha-ui/www/nina" CACHE PATH "her screens' www (scenes/, nina-icons.js)")

find_package(Qt6 6.8 REQUIRED COMPONENTS Core Gui Network Qml Quick QuickControls2 Svg ShaderTools Test QuickTest)
if(NINA_QT_GRPC)
  find_package(Qt6 6.8 COMPONENTS Protobuf ProtobufWellKnownTypes Grpc)
  if(NOT Qt6Grpc_FOUND OR NOT Qt6ProtobufWellKnownTypes_FOUND)
    message(WARNING "QtGrpc not found: built without the gRPC port (the app runs only with --fake)")
    set(NINA_QT_GRPC OFF)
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

qt_add_library(ninaview STATIC)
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
    src/icons.h src/icons.cpp
    src/profiles.h src/profiles.cpp
    src/instance.h src/instance.cpp
    src/senses.h src/senses.cpp
  QML_FILES
    qml/Theme.qml
    qml/Main.qml
    qml/Panel.qml qml/Chat.qml qml/PanelCard.qml qml/Picker.qml qml/TopBar.qml qml/BarButton.qml qml/FaceView.qml qml/PagesView.qml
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

if(NINA_QT_PROBE)
  target_sources(ninaview PRIVATE src/probe.h src/probe.cpp)
  target_compile_definitions(ninaview PUBLIC NINA_QT_PROBE=1)
endif()

if(NINA_QT_GRPC)
  qt_add_protobuf(ninaview PROTO_FILES proto/panel.proto)
  qt_add_grpc(ninaview CLIENT PROTO_FILES proto/panel.proto)
  target_sources(ninaview PRIVATE src/grpcport.h src/grpcport.cpp src/core.h src/core.cpp)
  target_compile_definitions(ninaview PUBLIC NINA_QT_GRPC=1)
  target_link_libraries(ninaview PUBLIC Qt6::Protobuf Qt6::ProtobufWellKnownTypes Qt6::Grpc)
endif()

qt_add_executable(nina-qt src/main.cpp)
target_link_libraries(nina-qt PRIVATE ninaview ninaviewplugin)

# tests (ctest): the port's reading, the screen record's rules, the catalog and a plugin's card in QML; offscreen
enable_testing()
set(TEST_ENV "QT_QPA_PLATFORM=offscreen;QT_QUICK_BACKEND=software")
foreach(t port screen senses)
  qt_add_executable(tst_${t} tests/tst_${t}.cpp)
  target_link_libraries(tst_${t} PRIVATE ninaview ninaviewplugin Qt6::Test)
  target_compile_definitions(tst_${t} PRIVATE FIXTURES="${CMAKE_CURRENT_SOURCE_DIR}/tests/fixtures"
    FSTTM_LIVE_DIR="${FSTTM_LIVE_DIR}")
  add_test(NAME ${t} COMMAND tst_${t})
  set_tests_properties(${t} PROPERTIES ENVIRONMENT "${TEST_ENV}")
endforeach()
qt_add_executable(tst_qml tests/tst_qml.cpp)
target_link_libraries(tst_qml PRIVATE ninaview ninaviewplugin Qt6::QuickTest)
target_compile_definitions(tst_qml PRIVATE QUICK_TEST_SOURCE_DIR="${CMAKE_CURRENT_SOURCE_DIR}/tests"
  FIXTURES="${CMAKE_CURRENT_SOURCE_DIR}/tests/fixtures")
add_test(NAME qml COMMAND tst_qml)
set_tests_properties(qml PROPERTIES ENVIRONMENT "${TEST_ENV}")

# the typed messages read and written as protojson by the gRPC port: fsttm-live's fixtures, typed and back, the same
if(NINA_QT_GRPC)
  qt_add_executable(tst_grpcjson tests/tst_grpcjson.cpp)
  target_link_libraries(tst_grpcjson PRIVATE ninaview ninaviewplugin Qt6::Test)
  target_compile_definitions(tst_grpcjson PRIVATE FIXTURES="${CMAKE_CURRENT_SOURCE_DIR}/tests/fixtures")
  add_test(NAME grpcjson COMMAND tst_grpcjson)
  set_tests_properties(grpcjson PROPERTIES ENVIRONMENT "${TEST_ENV}")
  qt_add_executable(tst_profiles tests/tst_profiles.cpp)
  target_link_libraries(tst_profiles PRIVATE ninaview ninaviewplugin Qt6::Test)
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
