# Border-line's panel from the keyboard

Super+Y opens the panel (`shell/hypr/borderline.lua`). It is a list of the
agents' notifications, and every step works without the mouse. Keys work only
while the panel is open, and none of them holds Super, Ctrl or Alt, so
Omarchy's shortcuts stay as they are.

| Key | What it does |
| --- | --- |
| Down, j, Tab | next card |
| Up, k, Shift+Tab | card before |
| Home / End | first / last card |
| Enter, Space | read the chosen card in full; again folds it up |
| d, Delete, Backspace | dismiss the chosen card |
| u | bring back every dismissed card |
| g | go to the agent's window (only with the `focusEnabled` setting) |
| b | back to the window you came from (same setting) |
| r | refresh |
| Esc, q | close |

- A dismissed card is hidden, and the bar stops counting it, until the card
  changes (a new state or a new question). It is kept in memory only.
- No key and no button answers an agent. A plain question or a request for a
  yes is answered in the agent's own window.
- A plain question has a solid accent bar down its side and a filled tag; a
  card at work is quiet, with a still hourglass; a request for a yes keeps the
  frame of permissions, in the theme's warning colour. The chosen card has a frame in the text colour.
- Make and Arrange are switched off and their code is kept. To bring them back
  as tabs 2 and 3: `omarchy bar set borderline.panel moreTabs true --json`.
- Keys and dismissal: `shell/plugins/borderline.panel/Notices.js`, tested in
  `tests/plugin-model.test.mjs`.

![The panel with a request for a yes, a plain question opened to read, a card at work and one done](../previews/panel-keyboard.png)
