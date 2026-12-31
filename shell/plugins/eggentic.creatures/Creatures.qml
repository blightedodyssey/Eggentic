import QtQuick

// One creature for each agent, standing on the window in use. A plugin of its
// own, loaded with the shell, so a fault here leaves the panel alone. Without a
// skin there are no drawings: nothing is asked, watched or drawn then.
Item {
  id: root

  // Omarchy asks these of every panel. This one has nothing to open.
  function open(payloadJson) {}
  function close() {}

  SkinSource { id: source }

  Loader {
    active: source.skin !== null
    sourceComponent: Crew {
      // The last skin while this one is on its way out.
      property var last: null
      Component.onCompleted: last = source.skin
      skin: source.skin !== null ? source.skin : last
      family: source.family
    }
  }
}
