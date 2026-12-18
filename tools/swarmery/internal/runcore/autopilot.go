package runcore

// AutopilotMaxAnswersPerPhase bounds the answers a plan's autopilot gives on one
// phase. Here because both sides need the same number: the orchestrator's prompt
// (planrun) quotes it and the answer policy (phaserun) enforces it.
const AutopilotMaxAnswersPerPhase = 3
