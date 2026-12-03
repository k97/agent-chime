// Dev bundle only (VITE_AGENTATION=1, see dev-bundle.sh). agentation is PolyForm Shield,
// so it is never part of a build that ships. Its own React root sits outside <main>, so
// the app's click, change, input and focusout handlers never see the toolbar's events.
import {createElement} from "react";
import {createRoot} from "react-dom/client";
import {Agentation} from "agentation";

createRoot(document.body.appendChild(document.createElement("div"))).render(createElement(Agentation));
