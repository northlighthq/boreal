package com.windgatesh.windgate;

import android.graphics.Bitmap;
import android.graphics.Canvas;
import android.graphics.Color;
import android.graphics.Paint;
import android.graphics.Path;
import android.graphics.drawable.Icon;

final class Mark {
	private static final int SIDE = 96;
	private static final float WIDTH = 810;
	private static final float HEIGHT = 378;
	private static final float STEP = 330;
	private static final float MARGIN = 4;

	private Mark() {
	}

	static Icon icon() {
		Bitmap bitmap = Bitmap.createBitmap(SIDE, SIDE, Bitmap.Config.ARGB_8888);
		Canvas canvas = new Canvas(bitmap);
		Paint paint = new Paint(Paint.ANTI_ALIAS_FLAG);
		float scale = (SIDE - 2 * MARGIN) / WIDTH;
		paint.setColor(Color.WHITE);
		canvas.translate(MARGIN, (SIDE - HEIGHT * scale) / 2);
		canvas.scale(scale, scale);
		canvas.drawPath(wave(0), paint);
		canvas.drawPath(wave(STEP), paint);
		canvas.drawRoundRect(660, 0, 810, 189, 36, 36, paint);
		return Icon.createWithBitmap(bitmap);
	}

	private static Path wave(float shift) {
		Path path = new Path();
		path.moveTo(0, 0);
		path.cubicTo(40, 0, 77.7f, 17.6f, 113.2f, 52.9f);
		path.lineTo(196.8f, 136.1f);
		path.cubicTo(232.3f, 171.4f, 275, 189, 310, 189);
		path.lineTo(310, 378);
		path.cubicTo(275, 378, 232.3f, 360.4f, 196.8f, 325.1f);
		path.lineTo(113.2f, 241.9f);
		path.cubicTo(77.7f, 206.6f, 40, 189, 0, 189);
		path.close();
		path.offset(shift, 0);
		return path;
	}
}
