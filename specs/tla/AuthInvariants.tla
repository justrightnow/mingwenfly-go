---- MODULE AuthInvariants ----
EXTENDS Integers

CONSTANT Atomic
CONSTANT Scenario

VARIABLES users, admins, phase1, phase2, obs1, obs2

vars == <<users, admins, phase1, phase2, obs1, obs2>>

Init ==
    /\ phase1 = "idle" /\ phase2 = "idle"
    /\ obs1 = 0 /\ obs2 = 0
    /\ IF Scenario = "bootstrap"
       THEN users = 0 /\ admins = 0
       ELSE users = 2 /\ admins = 2

\* Bootstrap scenario: first user is admin and claims legacy data.
Register1Atomic ==
    /\ Atomic /\ Scenario = "bootstrap" /\ phase1 = "idle" /\ users < 2
    /\ users' = users + 1
    /\ admins' = admins + (IF users = 0 THEN 1 ELSE 0)
    /\ phase1' = "done"
    /\ UNCHANGED <<phase2, obs1, obs2>>

Register2Atomic ==
    /\ Atomic /\ Scenario = "bootstrap" /\ phase2 = "idle" /\ users < 2
    /\ users' = users + 1
    /\ admins' = admins + (IF users = 0 THEN 1 ELSE 0)
    /\ phase2' = "done"
    /\ UNCHANGED <<phase1, obs1, obs2>>

Register1Read ==
    /\ ~Atomic /\ Scenario = "bootstrap" /\ phase1 = "idle"
    /\ obs1' = users
    /\ phase1' = "read"
    /\ UNCHANGED <<users, admins, phase2, obs2>>

Register1Insert ==
    /\ ~Atomic /\ Scenario = "bootstrap" /\ phase1 = "read" /\ users < 2
    /\ users' = users + 1
    /\ admins' = admins + (IF obs1 = 0 THEN 1 ELSE 0)
    /\ phase1' = "done"
    /\ UNCHANGED <<phase2, obs1, obs2>>

Register2Read ==
    /\ ~Atomic /\ Scenario = "bootstrap" /\ phase2 = "idle"
    /\ obs2' = users
    /\ phase2' = "read"
    /\ UNCHANGED <<users, admins, phase1, obs1>>

Register2Insert ==
    /\ ~Atomic /\ Scenario = "bootstrap" /\ phase2 = "read" /\ users < 2
    /\ users' = users + 1
    /\ admins' = admins + (IF obs2 = 0 THEN 1 ELSE 0)
    /\ phase2' = "done"
    /\ UNCHANGED <<phase1, obs1, obs2>>

\* Last-admin scenario: two admins concurrently demote themselves.
Demote1Atomic ==
    /\ Atomic /\ Scenario = "lastAdmin" /\ phase1 = "idle" /\ admins > 1
    /\ admins' = admins - 1
    /\ phase1' = "done"
    /\ UNCHANGED <<users, phase2, obs1, obs2>>

Demote2Atomic ==
    /\ Atomic /\ Scenario = "lastAdmin" /\ phase2 = "idle" /\ admins > 1
    /\ admins' = admins - 1
    /\ phase2' = "done"
    /\ UNCHANGED <<users, phase1, obs1, obs2>>

Demote1Read ==
    /\ ~Atomic /\ Scenario = "lastAdmin" /\ phase1 = "idle" /\ admins > 0
    /\ obs1' = admins
    /\ phase1' = "read"
    /\ UNCHANGED <<users, admins, phase2, obs2>>

Demote1Write ==
    /\ ~Atomic /\ Scenario = "lastAdmin" /\ phase1 = "read" /\ obs1 > 1
    /\ admins' = admins - 1
    /\ phase1' = "done"
    /\ UNCHANGED <<users, phase2, obs1, obs2>>

Demote2Read ==
    /\ ~Atomic /\ Scenario = "lastAdmin" /\ phase2 = "idle" /\ admins > 0
    /\ obs2' = admins
    /\ phase2' = "read"
    /\ UNCHANGED <<users, admins, phase1, obs1>>

Demote2Write ==
    /\ ~Atomic /\ Scenario = "lastAdmin" /\ phase2 = "read" /\ obs2 > 1
    /\ admins' = admins - 1
    /\ phase2' = "done"
    /\ UNCHANGED <<users, phase1, obs1, obs2>>

Stutter == UNCHANGED vars

Next ==
    \/ Register1Atomic \/ Register2Atomic
    \/ Register1Read \/ Register1Insert
    \/ Register2Read \/ Register2Insert
    \/ Demote1Atomic \/ Demote2Atomic
    \/ Demote1Read \/ Demote1Write
    \/ Demote2Read \/ Demote2Write \/ Stutter

Spec == Init /\ [][Next]_vars

\* Bootstrap must produce exactly one admin; lastAdmin must keep at least one.
AdminsValid ==
    IF Scenario = "bootstrap" THEN admins <= 1 ELSE admins >= 1

====
