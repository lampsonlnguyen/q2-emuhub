/* The Q2's screen: 375 x 320 upright, held by the framebuffer as a 320 x 375 portrait panel. */
#ifndef SCREEN_H
#define SCREEN_H
#define VIEW_W 375
#define VIEW_H 320
#define PANEL_W 320
#define PANEL_H 375
/* view (X, Y) -> panel: row X, column 319 - Y (Q2 Pod's own rule for touches and screenshots) */
#define PANEL_AT(p, X, Y) ((p)[(X) * PANEL_W + (VIEW_H - 1 - (Y))])
#endif
