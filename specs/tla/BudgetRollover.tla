---- MODULE BudgetRollover ----
EXTENDS Integers

CONSTANT Atomic
CONSTANT Now

VARIABLES period, steps, done

vars == <<period, steps, done>>

Init == period = 0 /\ steps = 0 /\ done = FALSE

\* Fixed implementation: jump directly to the period containing Now.
RolloverAtomic ==
    /\ Atomic /\ ~done /\ period < Now
    /\ period' = Now
    /\ steps' = steps + 1
    /\ UNCHANGED done

\* Buggy implementation: fixed iteration cap (previously 5000).
RolloverStep ==
    /\ ~Atomic /\ ~done /\ period < Now /\ steps < 2
    /\ period' = period + 1
    /\ steps' = steps + 1
    /\ UNCHANGED done

Finish ==
    /\ ~done
    /\ ((Atomic /\ period = Now) \/ (~Atomic /\ steps = 2))
    /\ done' = TRUE
    /\ UNCHANGED <<period, steps>>

Stutter == UNCHANGED vars

Next == RolloverAtomic \/ RolloverStep \/ Finish \/ Stutter

Spec == Init /\ [][Next]_vars

RolledToCurrent == done => period = Now

====
