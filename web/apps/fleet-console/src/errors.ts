// The console's own errors: each is reported to fleet control, which logs it
// where the operator already reads. Imported first, so that it hears an error
// from any module after it.
import { reportErrors, toFleetControl } from '@lfm/error-reports';

reportErrors('fleet-console', toFleetControl);
