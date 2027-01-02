# Coding teams coordinate sessions and leave project work to them

- Status: accepted
- Date: 2027-01-01
- Deciders: project owner

## Context

A lead needs reports from several sessions and a way to judge how long
their accounts can keep working. Each project already has its own tools
for running work and interpreting the results.

## Decision

TeaNode carries messages, observes session and account information and
reads change and check pages. It suggests actions and types what a person
or lead requested. Each session runs and watches its own commands, reads
its own files and decides what the output means. The lead decides when
to merge or deploy.

## Consequences

A project must report what only it can see. TeaNode can collect those
reports for a new lead without understanding the project, reading its
logs or running its scripts. A forecast alone never moves work.
