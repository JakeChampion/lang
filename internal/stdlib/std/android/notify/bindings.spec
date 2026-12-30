android.app.Notification -
android.app.Notification$Builder <init>(Landroid/content/Context;)V <init>(Landroid/content/Context;Ljava/lang/String;)V? setSmallIcon(I)Landroid/app/Notification$Builder; setContentTitle setContentText setOngoing setAutoCancel setProgress setContentIntent setStyle addAction(ILjava/lang/CharSequence;Landroid/app/PendingIntent;)Landroid/app/Notification$Builder; build
android.app.Notification$BigTextStyle <init>()V bigText
android.app.Notification$Style -
android.app.NotificationChannel <init>(Ljava/lang/String;Ljava/lang/CharSequence;I)V
android.app.NotificationManager areNotificationsEnabled()Z? cancel(I)V createNotificationChannel(Landroid/app/NotificationChannel;)V? notify(ILandroid/app/Notification;)V
android.app.PendingIntent getActivity(Landroid/content/Context;ILandroid/content/Intent;I)Landroid/app/PendingIntent; getService(Landroid/content/Context;ILandroid/content/Intent;I)Landroid/app/PendingIntent;
android.content.Context getPackageManager getPackageName getSystemService(Ljava/lang/String;)Ljava/lang/Object;
android.content.Intent <init>(Ljava/lang/String;)V setAction setClassName(Ljava/lang/String;Ljava/lang/String;)Landroid/content/Intent;
android.content.pm.PackageManager getLaunchIntentForPackage
