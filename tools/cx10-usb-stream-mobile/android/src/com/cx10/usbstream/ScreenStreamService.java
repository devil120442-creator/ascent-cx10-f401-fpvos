package com.cx10.usbstream;

import android.app.Notification;
import android.app.NotificationChannel;
import android.app.NotificationManager;
import android.app.Service;
import android.content.Context;
import android.content.Intent;
import android.content.pm.ServiceInfo;
import android.os.Build;
import android.os.Handler;
import android.os.IBinder;
import android.os.Looper;

/**
 * Foreground service shell for MediaProjection screen capture
 * (v20 screen -> goggles). Android requires a running
 * foreground service of type mediaProjection before
 * createVirtualDisplay on newer releases; the capture/encode
 * work itself lives in ScreenStreamer, this service only
 * holds the foreground state and the visible notification so
 * the user always knows the screen is being sent.
 */
public final class ScreenStreamService extends Service {

    private static final String CHANNEL = "cx10-screen-stream";
    private static final int NOTIF_ID = 21;

    private static volatile boolean foregroundReady;
    private static Runnable readyCallback;

    /**
     * Start the FGS and run onReady only after startForeground()
     * has completed. Android (Pad 5 / Android 13+ in the field,
     * stricter on 14) throws SecurityException from
     * getMediaProjection() unless a mediaProjection FGS is
     * already running -- starting it afterwards is too late.
     */
    public static synchronized void start(Context context,
                                          Runnable onReady) {
        if (foregroundReady) {
            new Handler(Looper.getMainLooper()).post(onReady);
            return;
        }
        readyCallback = onReady;
        Intent intent = new Intent(context, ScreenStreamService.class);
        if (Build.VERSION.SDK_INT >= 26) {
            context.startForegroundService(intent);
        } else {
            context.startService(intent);
        }
    }

    private static synchronized void markReady() {
        foregroundReady = true;
        Runnable cb = readyCallback;
        readyCallback = null;
        if (cb != null) cb.run();
    }

    public static void stop(Context context) {
        context.stopService(new Intent(context, ScreenStreamService.class));
    }

    @Override
    public void onCreate() {
        super.onCreate();
        NotificationManager nm = (NotificationManager)
                getSystemService(Context.NOTIFICATION_SERVICE);
        if (Build.VERSION.SDK_INT >= 26 && nm != null) {
            nm.createNotificationChannel(new NotificationChannel(
                    CHANNEL, "CX10 螢幕串流",
                    NotificationManager.IMPORTANCE_LOW));
        }
        Notification.Builder builder = Build.VERSION.SDK_INT >= 26
                ? new Notification.Builder(this, CHANNEL)
                : new Notification.Builder(this);
        Notification notif = builder
                .setContentTitle("CX10 螢幕串流到眼鏡")
                .setContentText("平板畫面正在傳送到眼鏡，停止請回 CX10 app 按停止")
                .setSmallIcon(android.R.drawable.presence_video_online)
                .setOngoing(true)
                .build();
        if (Build.VERSION.SDK_INT >= 29) {
            startForeground(NOTIF_ID, notif,
                    ServiceInfo.FOREGROUND_SERVICE_TYPE_MEDIA_PROJECTION);
        } else {
            startForeground(NOTIF_ID, notif);
        }
        markReady();
    }

    @Override
    public void onDestroy() {
        synchronized (ScreenStreamService.class) {
            foregroundReady = false;
            readyCallback = null;
        }
        super.onDestroy();
    }

    @Override
    public int onStartCommand(Intent intent, int flags, int startId) {
        return START_NOT_STICKY;
    }

    @Override
    public IBinder onBind(Intent intent) {
        return null;
    }
}
