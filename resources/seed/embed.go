package seed

import _ "embed"

// TransformerCourseJSON holds the built-in seed course data for first-launch onboarding.
//
//go:embed transformer_course.json
var TransformerCourseJSON []byte
