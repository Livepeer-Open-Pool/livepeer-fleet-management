// The public site's own errors: each is reported to the first region's pool,
// which logs it where the operator already reads. Every live part loads this
// with the site's config; where the pages are rendered, it does nothing.
import { reportErrors, toFirstRegion } from '@lfm/error-reports';

reportErrors('public', toFirstRegion);
