import QtQuick

// One creature for each agent, standing on the window in use. A plugin of its
// own, loaded with the shell, so a fault here leaves the panel alone. Without a
// skin there are no drawings: nothing is asked, watched or drawn then.
Item {
  id: root

  // Omarchy asks these of every panel. This one has nothing to open.
  function open(payloadJson) {}
  function close() {}

  // Not called "source": a Loader has a property of that name, and it would win.
  SkinSource { id: wardrobe }

  Loader {
    active: wardrobe.skin !== null
    sourceComponent: Crew {
      // The last skin while this one is on its way out.
      property var last: null
      Component.onCompleted: last = wardrobe.skin
      skin: wardrobe.skin !== null ? wardrobe.skin : last
      family: wardrobe.family
    }
  }
}
