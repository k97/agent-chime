import {App} from "../bindings/github.com/777genius/agent-notifications/desktop";

const output = document.getElementById("ping")!;

App.Ping().then(
    (reply) => { output.textContent = `Ping: ${reply}`; },
    (error) => { output.textContent = `Ping failed: ${error}`; },
);
