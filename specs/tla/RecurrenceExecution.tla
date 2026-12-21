---- MODULE RecurrenceExecution ----
EXTENDS Integers

CONSTANT Atomic
CONSTANT InitialRemaining

VARIABLES remaining, txCount, pending

vars == <<remaining, txCount, pending>>

Init == remaining = InitialRemaining /\ txCount = 0 /\ pending = 0

\* Fixed implementation: create transaction, apply balances and advance the
\* schedule in one atomic step.
RunAtomic ==
    /\ Atomic
    /\ remaining > 0
    /\ remaining' = remaining - 1
    /\ txCount' = txCount + 1
    /\ pending' = pending

\* Buggy implementation: create first, advance later. Two concurrent callers
\* can both pass CanRun before either advances the schedule.
CreateTx ==
    /\ ~Atomic
    /\ remaining > 0
    /\ pending < 2
    /\ txCount' = txCount + 1
    /\ pending' = pending + 1
    /\ UNCHANGED remaining

AdvanceSchedule ==
    /\ ~Atomic
    /\ pending > 0
    /\ remaining' = remaining - 1
    /\ pending' = pending - 1
    /\ UNCHANGED txCount

Stutter == UNCHANGED vars

Next == RunAtomic \/ CreateTx \/ AdvanceSchedule \/ Stutter

Spec == Init /\ [][Next]_vars

\* Each created transaction must correspond to one advanced occurrence.
ProgressMatchesTransactions == txCount + remaining = InitialRemaining

\* At most one transaction may be created for the current occurrence.
NoDuplicateForOccurrence == pending <= 1

====
