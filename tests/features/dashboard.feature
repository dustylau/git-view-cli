Feature: Discover the full-screen terminal workspace
  Scenario: Discover the dashboard and its shortcut menu
    Given a Git fixture "no git"
    When I run git-view with "help"
    Then the exit code is 0
    And stdout contains "dashboard"
    And stdout contains "shortcut menu"
    And stdout contains "--line"

  Scenario: Dashboard reports when a screen is unavailable
    Given a Git fixture "mixed"
    When I run git-view with "dashboard"
    Then the exit code is 2
    And stderr contains "terminal"
    And stdout is empty
    And the fixture is unchanged

  Scenario: The scrolling session remains terminal-only
    Given a Git fixture "mixed"
    When I run git-view with "interactive --line"
    Then the exit code is 2
    And stderr contains "terminal"
    And stdout is empty
