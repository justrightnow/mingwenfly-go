---- MODULE TOTPReplay ----
EXTENDS Integers

CONSTANT Atomic

VARIABLES lastUsed, accepted

vars == <<lastUsed, accepted>>

Init == lastUsed = 0 /\ accepted = 0

\* Fixed implementation: verify and consume the time-step counter atomically.
Consume ==
    /\ Atomic
    /\ lastUsed < 1
    /\ lastUsed' = 1
    /\ accepted' = accepted + 1

\* Buggy implementation: verify the code without recording that it was used.
Accept ==
    /\ ~Atomic
    /\ accepted < 2
    /\ accepted' = accepted + 1
    /\ UNCHANGED lastUsed

Stutter == UNCHANGED vars

Next == Consume \/ Accept \/ Stutter

Spec == Init /\ [][Next]_vars

SingleUseCode == accepted <= 1

====
