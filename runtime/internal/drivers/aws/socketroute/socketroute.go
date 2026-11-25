// Package socketroute names the one contract between the Lambda entry point and the WebSocket broadcaster: the guard
// path a WebSocket API $default message is posted to, and the header that carries the connection it came from. Both
// lambdart, which posts the message, and broadcast, which mounts the handler and reads the header, use these names,
// so the two sides cannot drift apart. It uses the standard library alone.
package socketroute

// MessagesPath is the guard path each WebSocket API $default message is posted to.
const MessagesPath = "/api/streams/websocket/messages"

// ConnectionHeader carries the WebSocket API connection id of a posted message. Only the Lambda entry point sets it,
// from the event's requestContext; a value the client wrote is never passed on.
const ConnectionHeader = "X-Baori-Connection-Id"
