---- MODULE NotificationRead ----
EXTENDS Integers

CONSTANT Monotonic

VARIABLES exists, read, everRead

vars == <<exists, read, everRead>>

Init == exists = FALSE /\ read = FALSE /\ everRead = FALSE

Create ==
    /\ ~exists
    /\ exists' = TRUE /\ read' = FALSE /\ everRead' = FALSE

MarkRead ==
    /\ exists /\ ~read
    /\ read' = TRUE /\ everRead' = TRUE
    /\ UNCHANGED exists

MarkUnread ==
    /\ ~Monotonic /\ exists /\ read
    /\ read' = FALSE
    /\ UNCHANGED <<exists, everRead>>

Stutter == UNCHANGED vars

Next == \/ Create \/ MarkRead \/ MarkUnread \/ Stutter

Spec == Init /\ [][Next]_vars

ReadMonotonic == exists => (everRead => read)

====
