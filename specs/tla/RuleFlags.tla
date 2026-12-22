---- MODULE RuleFlags ----
EXTENDS Integers

CONSTANT ClearFlags

VARIABLES stop, any, group, cleared

vars == <<stop, any, group, cleared>>

Init == stop = FALSE /\ any = FALSE /\ group = 0 /\ cleared = FALSE

SetAllTrue ==
    /\ ~stop /\ ~any /\ group = 0
    /\ stop' = TRUE /\ any' = TRUE /\ group' = 1
    /\ cleared' = FALSE

ClearRule ==
    /\ stop /\ any /\ group = 1
    /\ cleared' = TRUE
    /\ stop' = IF ClearFlags THEN FALSE ELSE stop
    /\ any' = IF ClearFlags THEN FALSE ELSE any
    /\ group' = IF ClearFlags THEN 0 ELSE group

Stutter == UNCHANGED vars

Next == \/ SetAllTrue \/ ClearRule \/ Stutter

Spec == Init /\ [][Next]_vars

FlagsCleared == cleared => (~stop /\ ~any /\ group = 0)

====
