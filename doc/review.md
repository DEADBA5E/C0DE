# Code Review

Common questions:

Can it be simpler? Are there ways to accomplish the goal without major API or database changes?

Does it reuse common components? Are there existing components and subsystems to reuse, or to extract for reuse?

Is it the right size? Ideal is one or two "vertical slices". Too small and it doesn't demonstrate end-to-end functionality. Too large and it is best to break it up.

Do the commit messages read like user-facing release notes? They should say what changes for people using the code and why, not narrate the code changes that the diff already shows.
