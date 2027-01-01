/** The AG-UI event names Baori emits. */
export const eventTypes = [
  'RUN_STARTED',
  'RUN_FINISHED',
  'RUN_ERROR',
  'STEP_STARTED',
  'STEP_FINISHED',
  'TOOL_CALL_START',
  'TOOL_CALL_ARGS',
  'TOOL_CALL_END',
  'TOOL_CALL_RESULT',
  'TEXT_MESSAGE_START',
  'TEXT_MESSAGE_CONTENT',
  'TEXT_MESSAGE_END',
  'STATE_SNAPSHOT',
  'CUSTOM',
] as const

export { customEventNames, parkReasons, type CustomEventName, type ParkReason } from './types.js'
