// The entry. The console owns the whole page, so its router turns the
// page's same-origin links into in-app navigations; it is provided before
// importing the shell registers <fleet-console>. Before either, the console
// starts reporting its own errors.
import './errors.ts';
import './router.ts';
import './console.ts';
