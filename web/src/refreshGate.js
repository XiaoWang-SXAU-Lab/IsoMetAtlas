// A tiny monotonic request gate. Starting a new refresh invalidates every
// older in-flight refresh, so a slow response for job A can never overwrite
// the selection/details for job B.
export function createRefreshGate() {
  let current = 0
  return {
    begin() {
      current += 1
      return current
    },
    isCurrent(token) {
      return token === current
    },
    invalidate() {
      current += 1
    },
  }
}
