// Her Google setup page (SetupPage, the desktop's): it loads, and it is the GoogleSetup main made for the profile's
// window that it shows (tst_qml sets one up as main does: a home with Nina's client), not one QML made of its own;
// its services offered with their switches. The steps themselves: tst_google.
import QtQuick
import QtTest
import Nina

TestCase {
    id: tc
    name: "Setup"
    when: windowShown
    visible: true
    width: 450; height: 800

    Component { id: pageC; SetupPage { width: 450; height: 760 } }

    function test_thePageIsTheProfilesSetup() {
        const p = createTemporaryObject(pageC, tc);
        verify(p);
        compare(GoogleSetup.step, "choose");
        verify(GoogleSetup.available, "main's instance (a home with Nina's client), not QML's own: " + GoogleSetup.why);
        verify(!findChild(p, "setup-unavailable").visible);
        verify(findChild(p, "setup-signin").visible, "Sign in offered");
        compare(findChild(p, "setup-step").text, "choose");
    }

    function test_itsServicesAndTheirDefaults() {
        const ids = GoogleSetup.services.map(s => s.id);
        compare(ids.length, 8);
        for (const id of ["calendar", "tasks", "photos", "youtube", "voice", "gmail", "documents", "contacts"])
            verify(ids.indexOf(id) >= 0, id);
        const chosen = GoogleSetup.services.filter(s => s.chosen).map(s => s.id).sort();
        compare(chosen, ["calendar", "tasks", "voice"]);
        verify(GoogleSetup.services.filter(s => s.warn).length === 2, "Gmail and Drive warned");
        GoogleSetup.choose("photos", true);
        verify(GoogleSetup.services.find(s => s.id === "photos").chosen);
        GoogleSetup.choose("photos", false);
        verify(!GoogleSetup.services.find(s => s.id === "photos").chosen);
    }
}
