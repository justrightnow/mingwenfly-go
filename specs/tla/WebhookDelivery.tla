---- MODULE WebhookDelivery ----
EXTENDS Integers

VARIABLES attempts, delivered, recorded, deliveries, notifications

vars == <<attempts, delivered, recorded, deliveries, notifications>>

Init ==
    /\ attempts = 0 /\ delivered = FALSE /\ recorded = FALSE
    /\ deliveries = 0 /\ notifications = 0

AttemptSuccess ==
    /\ ~delivered /\ ~recorded /\ attempts < 3
    /\ attempts' = attempts + 1
    /\ delivered' = TRUE
    /\ UNCHANGED <<recorded, deliveries, notifications>>

AttemptFail ==
    /\ ~delivered /\ ~recorded /\ attempts < 3
    /\ attempts' = attempts + 1
    /\ UNCHANGED <<delivered, recorded, deliveries, notifications>>

Record ==
    /\ ~recorded /\ (delivered \/ attempts = 3)
    /\ recorded' = TRUE
    /\ deliveries' = deliveries + 1
    /\ notifications' = notifications + (IF delivered THEN 0 ELSE 1)
    /\ UNCHANGED <<attempts, delivered>>

Redeliver ==
    /\ recorded /\ deliveries < 2
    /\ deliveries' = deliveries + 1
    /\ UNCHANGED <<attempts, delivered, recorded, notifications>>

Stutter == UNCHANGED vars

Next == AttemptSuccess \/ AttemptFail \/ Record \/ Redeliver \/ Stutter

Spec == Init /\ [][Next]_vars

RetryBounded == attempts <= 3
RecordedHasAttempts == recorded => attempts >= 1
FailureNotifies == notifications <= deliveries

====
