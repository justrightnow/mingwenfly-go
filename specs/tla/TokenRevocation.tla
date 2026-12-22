---- MODULE TokenRevocation ----
EXTENDS Integers

VARIABLES exists, revoked, authenticated

vars == <<exists, revoked, authenticated>>

Init == exists = TRUE /\ revoked = FALSE /\ authenticated = FALSE

Authenticate ==
    /\ exists /\ ~revoked
    /\ authenticated' = TRUE
    /\ UNCHANGED <<exists, revoked>>

Revoke ==
    /\ exists /\ ~revoked
    /\ revoked' = TRUE
    /\ authenticated' = FALSE
    /\ UNCHANGED exists

Stutter == UNCHANGED vars

Next == \/ Authenticate \/ Revoke \/ Stutter

Spec == Init /\ [][Next]_vars

RevokedCannotAuthenticate == (exists /\ revoked) => ~authenticated
AuthImpliesActive == authenticated => (exists /\ ~revoked)

====
