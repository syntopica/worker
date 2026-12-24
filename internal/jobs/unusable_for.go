package jobs

// unusableFor is how long, in seconds, an executor kind that answered a job
// with nothing or against its schema leaves it to the others.
const unusableFor = 6 * hourSeconds
