// The warning that macOS alert volume is 0: notification sounds play at it, so every banner is silent.
// Not closable: it describes a live problem. Sounds and the picker's test result both show it.
import {icon} from "./icons";

export const soundAct = "pk-sound"; // pk-: Preferences passes only picker actions on to the picker
export const silentNotice = `<p class="notice">${icon("danger-triangle-linear")}<span>Your Mac's alert volume is 0, so notification sounds are silent. <button class="linkbtn" data-act="${soundAct}">Open Sound Settings</button></span></p>`;
