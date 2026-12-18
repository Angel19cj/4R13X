package telemetry

import (
	"context"

	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"
)

// OperationPlannerDecision is gen_ai.operation.name for one planner decision.
const OperationPlannerDecision = "planner.decision"

// PlannerDecision records one planner intent decision as a span named
// "artex.planner.decision", linked to the exploration-graph node the decision
// created. It is a no-op while trace export is off (the default), so it is safe
// to call on every intent.
//
// The span always carries the task id, the exploration id, the created intent's
// graph node id, and its priority — identifiers, not content. The one-sentence
// rationale (the intent summary, which is agent-written and may name targets) is
// attached only when content capture is opted into with
// OTEL_INSTRUMENTATION_GENAI_CAPTURE_CONTENT, matching how GenAI spans gate
// prompts and replies. The span is a point event (started and ended at once), so
// it marks when a decision was made without implying a duration.
func PlannerDecision(ctx context.Context, taskID, explorationID, nodeID int64, priority int, summary string) {
	if !Enabled() {
		return
	}
	attrs := []attribute.KeyValue{
		attribute.String(AttrOperationName, OperationPlannerDecision),
		attribute.Int64(AttrTaskID, taskID),
		attribute.Int64(AttrExplorationID, explorationID),
		attribute.Int64(AttrIntentNodeID, nodeID),
		attribute.Int(AttrIntentPriority, priority),
	}
	if ContentModeFromEnv() == ContentSpan && summary != "" {
		attrs = append(attrs, attribute.String(AttrIntentSummary, summary))
	}
	_, span := Tracer().Start(ctx, "artex.planner.decision", trace.WithAttributes(attrs...))
	span.End()
}
