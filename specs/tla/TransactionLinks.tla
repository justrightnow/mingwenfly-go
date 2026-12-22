---- MODULE TransactionLinks ----
EXTENDS Integers

CONSTANT FilterDeleted

VARIABLES txActive1, txActive2, linkExists

vars == <<txActive1, txActive2, linkExists>>

Init == txActive1 = TRUE /\ txActive2 = TRUE /\ linkExists = FALSE

CreateLink ==
    /\ txActive1 /\ txActive2 /\ ~linkExists
    /\ linkExists' = TRUE
    /\ UNCHANGED <<txActive1, txActive2>>

DeleteTx1 ==
    /\ txActive1
    /\ txActive1' = FALSE
    /\ UNCHANGED <<txActive2, linkExists>>

RestoreTx1 ==
    /\ ~txActive1
    /\ txActive1' = TRUE
    /\ UNCHANGED <<txActive2, linkExists>>

DeleteLink ==
    /\ linkExists
    /\ linkExists' = FALSE
    /\ UNCHANGED <<txActive1, txActive2>>

Stutter == UNCHANGED vars

Next == \/ CreateLink \/ DeleteTx1 \/ RestoreTx1 \/ DeleteLink \/ Stutter

Spec == Init /\ [][Next]_vars

visible == IF FilterDeleted THEN (linkExists /\ txActive1 /\ txActive2) ELSE linkExists

VisibleEndpointsActive == visible => (txActive1 /\ txActive2)

====
