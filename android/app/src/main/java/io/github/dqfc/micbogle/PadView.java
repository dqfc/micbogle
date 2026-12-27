package io.github.dqfc.micbogle;

import android.annotation.SuppressLint;
import android.content.Context;
import android.graphics.Canvas;
import android.graphics.Paint;
import android.graphics.Rect;
import android.graphics.RectF;
import android.os.Build;
import android.util.AttributeSet;
import android.view.HapticFeedbackConstants;
import android.view.MotionEvent;
import android.view.View;

import java.util.Collections;

/** Draws a Game Boy Advance's buttons and tells which of them the fingers are on. */
public class PadView extends View {
    interface Listener {
        void onButtons(int held);
    }

    /** A round or pill-shaped button. */
    private static final class Button {
        final int bit;
        final String label;
        final RectF area = new RectF();

        Button(int bit, String label) {
            this.bit = bit;
            this.label = label;
        }

        /** Whether a finger here presses it. That reaches a bit beyond its edge. */
        boolean touched(float x, float y, float reach) {
            float radius = area.height() / 2;
            float nearest = Math.max(area.left + radius, Math.min(area.right - radius, x));
            return Math.hypot(x - nearest, y - area.centerY()) <= radius + reach;
        }
    }

    private static final int COLOR_BUTTON = 0xFF2E3B38;
    private static final int COLOR_HELD = 0xFF7FD6BF;
    private static final int COLOR_LABEL = 0xFFE3EFEB;
    private static final int COLOR_LABEL_HELD = 0xFF00382C;

    private final Button a = new Button(Protocol.BUTTON_A, "A");
    private final Button b = new Button(Protocol.BUTTON_B, "B");
    private final Button l = new Button(Protocol.BUTTON_L, "L");
    private final Button r = new Button(Protocol.BUTTON_R, "R");
    private final Button select = new Button(Protocol.BUTTON_SELECT, "SELECT");
    private final Button start = new Button(Protocol.BUTTON_START, "START");
    private final Button[] buttons = {a, b, l, r, select, start};

    private final Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
    private float unit; // everything is in proportion to this
    private float crossX, crossY, crossRadius;
    private int held;
    private Listener listener;

    public PadView(Context context, AttributeSet attrs) {
        super(context, attrs);
        paint.setTextAlign(Paint.Align.CENTER);
    }

    void setOnButtons(Listener listener) {
        this.listener = listener;
    }

    void releaseAll() {
        hold(0);
    }

    @Override
    protected void onSizeChanged(int w, int h, int oldW, int oldH) {
        // Thumb-sized on a phone, and no bigger than that on a tablet. In portrait,
        // which only tablets and split screens have, it all sits at the bottom.
        unit = Math.min(Math.min(w / 20f, h / 10f), 40 * getResources().getDisplayMetrics().density);
        float middle = h - unit * 4.2f;
        crossRadius = unit * 2.7f;
        crossX = unit * 3.9f;
        crossY = middle;
        place(a, w - unit * 2.5f, middle - unit * 0.9f, 2.7f, 2.7f);
        place(b, w - unit * 5.8f, middle + unit * 0.9f, 2.7f, 2.7f);
        place(l, unit * 3.2f, middle - unit * 4.5f, 4.8f, 1.5f);
        place(r, w - unit * 3.2f, middle - unit * 4.5f, 4.8f, 1.5f);
        place(select, w / 2f - unit * 1.6f, h - unit * 1.4f, 2.6f, 1f);
        place(start, w / 2f + unit * 1.6f, h - unit * 1.4f, 2.6f, 1f);
        if (Build.VERSION.SDK_INT >= 29) {
            // A thumb sliding on the cross should not go "back". There is a button for that.
            setSystemGestureExclusionRects(Collections.singletonList(new Rect(0, 0, w, h)));
        }
    }

    private void place(Button button, float x, float y, float width, float height) {
        button.area.set(x - unit * width / 2, y - unit * height / 2,
                x + unit * width / 2, y + unit * height / 2);
    }

    @Override
    protected void onDraw(Canvas canvas) {
        drawCross(canvas);
        for (Button button : buttons) {
            boolean down = (held & button.bit) != 0;
            float radius = button.area.height() / 2;
            paint.setColor(down ? COLOR_HELD : COLOR_BUTTON);
            canvas.drawRoundRect(button.area, radius, radius, paint);
            paint.setColor(down ? COLOR_LABEL_HELD : COLOR_LABEL);
            paint.setTextSize(unit * (button == a || button == b ? 1.1f
                    : button == l || button == r ? 0.8f : 0.5f));
            canvas.drawText(button.label, button.area.centerX(),
                    button.area.centerY() - (paint.ascent() + paint.descent()) / 2, paint);
        }
    }

    private void drawCross(Canvas canvas) {
        float half = crossRadius / 3, corner = unit * 0.25f;
        paint.setColor(COLOR_BUTTON);
        canvas.drawRoundRect(crossX - crossRadius, crossY - half, crossX + crossRadius, crossY + half,
                corner, corner, paint);
        canvas.drawRoundRect(crossX - half, crossY - crossRadius, crossX + half, crossY + crossRadius,
                corner, corner, paint);
        paint.setColor(COLOR_HELD);
        if ((held & Protocol.BUTTON_LEFT) != 0) {
            canvas.drawRoundRect(crossX - crossRadius, crossY - half, crossX - half, crossY + half,
                    corner, corner, paint);
        }
        if ((held & Protocol.BUTTON_RIGHT) != 0) {
            canvas.drawRoundRect(crossX + half, crossY - half, crossX + crossRadius, crossY + half,
                    corner, corner, paint);
        }
        if ((held & Protocol.BUTTON_UP) != 0) {
            canvas.drawRoundRect(crossX - half, crossY - crossRadius, crossX + half, crossY - half,
                    corner, corner, paint);
        }
        if ((held & Protocol.BUTTON_DOWN) != 0) {
            canvas.drawRoundRect(crossX - half, crossY + half, crossX + half, crossY + crossRadius,
                    corner, corner, paint);
        }
    }

    // Works it out afresh from all fingers each time, so they can slide between buttons.
    @SuppressLint("ClickableViewAccessibility") // There is nothing to click, only to hold.
    @Override
    public boolean onTouchEvent(MotionEvent event) {
        int action = event.getActionMasked();
        int now = 0;
        if (action != MotionEvent.ACTION_UP && action != MotionEvent.ACTION_CANCEL) {
            for (int i = 0; i < event.getPointerCount(); i++) {
                if (action == MotionEvent.ACTION_POINTER_UP && i == event.getActionIndex()) continue;
                now |= at(event.getX(i), event.getY(i));
            }
        }
        hold(now);
        return true;
    }

    /** The buttons a finger here presses: between A and B it is both, as with a real thumb. */
    private int at(float x, float y) {
        int found = 0;
        for (Button button : buttons) {
            if (button.touched(x, y, unit * 0.6f)) found |= button.bit;
        }
        return found != 0 ? found : direction(x - crossX, y - crossY);
    }

    /** Eight directions, each an equal slice around the middle of the cross. */
    private int direction(float dx, float dy) {
        double distance = Math.hypot(dx, dy);
        if (distance < crossRadius * 0.2 || distance > crossRadius * 1.5) return 0;
        double diagonal = distance * Math.sin(Math.PI / 8);
        int found = 0;
        if (dx < -diagonal) found |= Protocol.BUTTON_LEFT;
        if (dx > diagonal) found |= Protocol.BUTTON_RIGHT;
        if (dy < -diagonal) found |= Protocol.BUTTON_UP;
        if (dy > diagonal) found |= Protocol.BUTTON_DOWN;
        return found;
    }

    private void hold(int now) {
        if (now == held) return;
        if ((now & ~held) != 0) performHapticFeedback(HapticFeedbackConstants.VIRTUAL_KEY);
        held = now;
        invalidate();
        if (listener != null) listener.onButtons(now);
    }
}
