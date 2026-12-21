---- MODULE TOTPSetup ----
EXTENDS Integers

CONSTANT Fixed

VARIABLES enabled, everEnabled, secret

vars == <<enabled, everEnabled, secret>>

Init == enabled = FALSE /\ everEnabled = FALSE /\ secret = 0

\* Fixed implementation: setup is rejected while TOTP is enabled.
SetupFixed ==
    /\ Fixed /\ ~enabled /\ secret < 2
    /\ secret' = secret + 1
    /\ UNCHANGED <<enabled, everEnabled>>

\* Buggy implementation: setup overwrites the secret and clears enabled.
SetupBuggy ==
    /\ ~Fixed /\ secret < 2
    /\ secret' = secret + 1
    /\ enabled' = FALSE
    /\ UNCHANGED everEnabled

Enable ==
    /\ ~enabled /\ secret > 0
    /\ enabled' = TRUE
    /\ everEnabled' = TRUE
    /\ UNCHANGED secret

Stutter == UNCHANGED vars

Next == SetupFixed \/ SetupBuggy \/ Enable \/ Stutter

Spec == Init /\ [][Next]_vars

NoSilentDisable == everEnabled => enabled

====
