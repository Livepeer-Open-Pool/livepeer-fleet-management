// Where the browser tests' fleet control and console listen, and the tokens
// the tests' fleet control knows. Test values only: nothing else uses them.
export const CONTROL_LISTEN = '127.0.0.1:18471';
export const CONTROL_URL = `http://${CONTROL_LISTEN}`;
export const CONSOLE_ORIGIN = 'http://127.0.0.1:18472';
export const API_TOKEN = 'e2e-operator-token';
export const RELAY_TOKEN = 'e2e-relay-token';
