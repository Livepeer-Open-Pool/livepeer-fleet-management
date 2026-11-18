// The site's own errors: each is reported to the first region's pool, which
// logs it where the operator already reads. Imported first, so that it hears
// an error from any module after it.
import { reportErrors, toFirstRegion } from '@lfm/error-reports';

reportErrors('member', toFirstRegion);
