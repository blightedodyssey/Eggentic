import QtQuick

// One card of the list: the skin's when one is on, else the plain one. The slot
// stays while the skin changes, so the choice and a click are not lost.
Item {
  id: root

  required property var item
  required property var strings
  property var skin: null
  property string family: ""
  property bool chosen: false
  property bool reading: false
  property bool focusEnabled: false
  property bool queueStale: false

  signal picked()
  signal goRequested(string itemId)

  implicitHeight: loader.item !== null ? loader.item.implicitHeight : 0

  Loader {
    id: loader
    width: root.width
    sourceComponent: root.skin !== null ? drawn : plain
  }

  Component {
    id: plain
    NoticeCard {
      item: root.item
      strings: root.strings
      chosen: root.chosen
      reading: root.reading
      focusEnabled: root.focusEnabled
      queueStale: root.queueStale
      onPicked: root.picked()
      onGoRequested: function(itemId) { root.goRequested(itemId) }
    }
  }

  Component {
    id: drawn
    SkinCard {
      item: root.item
      strings: root.strings
      // The last skin while this one is on its way out.
      skin: root.skin !== null ? root.skin : last
      property var last: null
      Component.onCompleted: last = root.skin
      family: root.family
      chosen: root.chosen
      reading: root.reading
      focusEnabled: root.focusEnabled
      queueStale: root.queueStale
      onPicked: root.picked()
      onGoRequested: function(itemId) { root.goRequested(itemId) }
    }
  }
}
