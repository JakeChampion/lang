# The classes of std/android/vpn. Write bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.app.Activity startActivityForResult(Landroid/content/Intent;I)V
android.app.PendingIntent getActivity(Landroid/content/Context;ILandroid/content/Intent;I)Landroid/app/PendingIntent;
android.app.Service stopSelf()V
android.content.Context getClassLoader getPackageManager getPackageName startService
android.content.Intent <init>(Landroid/content/Context;Ljava/lang/Class;)V
android.content.pm.PackageManager getLaunchIntentForPackage
android.net.VpnService prepare protect(I)Z isAlwaysOn? isLockdownEnabled?
android.net.VpnService$Builder <init> setSession setMtu setConfigureIntent addAddress(Ljava/lang/String;I)Landroid/net/VpnService$Builder; addRoute(Ljava/lang/String;I)Landroid/net/VpnService$Builder; addDnsServer(Ljava/lang/String;)Landroid/net/VpnService$Builder; addSearchDomain allowFamily addAllowedApplication addDisallowedApplication setMetered? establish
android.os.ParcelFileDescriptor detachFd
java.lang.ClassLoader loadClass(Ljava/lang/String;)Ljava/lang/Class;
