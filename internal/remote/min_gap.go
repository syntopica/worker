package remote

import "time"

// minGap keeps a key under the 20 requests per minute of free endpoints.
const minGap = 3100 * time.Millisecond
