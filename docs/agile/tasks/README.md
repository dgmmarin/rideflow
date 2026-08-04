# Tasks

A task is the unit a development agent executes in a single TDD cycle (RED → GREEN →
REFACTOR). Each task file states: the parent story, the service, the skill to load, the
exact test to write first, the change that makes it pass, and the done check.

Tasks here fully elaborate the two highest-risk stories (US-020 single-winner matching,
US-064 exactly-once capture) as worked examples of the expected granularity. For other
stories, the task checklist embedded in the story file is sufficient; an agent expands a
checklist item into this format if the step is non-trivial.

Task id format: `T-<storyNumber>-<step>`.
