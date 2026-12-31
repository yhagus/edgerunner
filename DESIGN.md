---
name: Edgerunner authentication
description: Sign-in, registration, verification and account recovery on the web.
colors:
  primary: "#5623cc"
  primary-hover: "#4115aa"
  paper: "#ffffff"
  ink: "#161036"
  muted: "#625b78"
  field-edge: "#938da8"
  lavender: "#e2dafa"
  caption: "#43366d"
  night: "#18142a"
  night-ink: "#f8f5ff"
  night-primary: "#bba2ff"
  night-muted: "#c7bddf"
  night-edge: "#766b8d"
typography:
  title:
    fontSize: "clamp(2rem, 3.2vw, 2.75rem)"
    fontWeight: 700
    lineHeight: 1.12
    letterSpacing: "-0.038em"
  story:
    fontSize: "clamp(2rem, 3.27vw, 4rem)"
    fontWeight: 700
    lineHeight: 1.14
    letterSpacing: "-0.038em"
  caption:
    fontSize: "clamp(1rem, 1.39vw, 1.375rem)"
    lineHeight: 1.5
  label:
    fontSize: "1rem"
    fontWeight: 560
  action:
    fontSize: "1.0625rem"
    fontWeight: 600
rounded:
  control: "0.6875rem"
  circle: "50%"
spacing:
  field-gap: "1.5rem"
  compact-gap: "1rem"
  alternate-gap: "1.625rem"
components:
  action:
    backgroundColor: "{colors.primary}"
    textColor: "{colors.paper}"
    rounded: "{rounded.control}"
    typography: "{typography.action}"
    width: "100%"
  action-hover:
    backgroundColor: "{colors.primary-hover}"
  field:
    height: "3.375rem"
    rounded: "{rounded.control}"
    width: "100%"
  hint-link:
    textColor: "{colors.primary}"
  motion-control:
    rounded: "{rounded.circle}"
    size: "2.625rem"
    textColor: "{colors.primary}"
  station:
    rounded: "{rounded.circle}"
    textColor: "{colors.primary}"
---
# Design System: Edgerunner authentication

## Overview

**Creative North Star: "Test track"**

The account form sits directly on a quiet surface. The Edgerunner mark, task heading and first field share one left edge.

On wide screens a chrome ball travels along a curved track. Three porcelain buttons explain how a test moves from writing to execution to investigation. The form works independently of the model.

**Key Characteristics:**
- A single centered column of full-width controls
- Violet focus cues against ink and white
- Polished rails and circular stations on lavender

## Colors

### Primary

Violet marks links, the caret, focus and submission. Dark mode lightens the links and focus cues while keeping the white-on-violet action.

### Neutral

Paper and ink switch to night and night ink on the form. Muted text carries guidance and alternate routes. The track keeps its lavender ground and dark caption in both themes.

## Typography

The task heading balances across lines. The story heading shares its tight tracking and has a larger upper limit. Caption text wraps within 28em with space reserved for two lines. Labels match the input text in size, with slightly smaller recovery hints (0.9375rem).

## Layout

Center the form within the available width up to 24.25rem. At 56rem and wider the form pane takes 45.8333% of the grid and the sticky track fills the remainder. Below that width only the account pane remains. At heights up to 750px the compact gap applies between form rows and the brand margin shrinks to 1.5rem.

## Elevation & Depth

**Track depth.** Keep the form flat and confine modeled depth to the rails, ball and stations.

## Shapes

Fields and primary actions share rounded corners and a 3.375rem minimum height. The circular stations appear elliptical in perspective. The pause control stays circular.

## Components

- **Fields** keep labels above the input. An invalid field uses the error ring. Visible focus takes precedence and adds a violet arrow on wide screens.
- **Password** pairs a trailing visibility toggle with recovery beside the current password label or length guidance below a new password.
- **Action** centers its label, darkens on hover and shows a wait cursor while disabled.
- **Links** underline on hover and show a 2px outline with a 3px offset on keyboard focus. Center alternate routes below the action.
- **Track** lifts a station on hover or focus during animation. Selection turns the icon blue and updates the caption. Pause and reduced motion keep the captions usable. A static illustration stands in when WebGL is unavailable.

## Do's and Don'ts

### Do:
- **Do** keep the mark and task heading visible without the track.
- **Do** preserve the 3px focus outline on track controls.

### Don't:
- **Don't** place account actions inside the illustration.
- **Don't** require animation to read a station caption.
