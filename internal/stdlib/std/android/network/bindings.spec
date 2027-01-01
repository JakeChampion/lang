# The classes of std/android/network. Write bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.content.Context getClassLoader getPackageManager getSystemService(Ljava/lang/String;)Ljava/lang/Object;
android.net.ConnectivityManager registerDefaultNetworkCallback(Landroid/net/ConnectivityManager$NetworkCallback;)V unregisterNetworkCallback(Landroid/net/ConnectivityManager$NetworkCallback;)V getConnectionOwnerUid?
android.net.ConnectivityManager$NetworkCallback <init>()V
android.net.NetworkCapabilities hasTransport
android.content.pm.PackageManager getPackageUid(Ljava/lang/String;I)I
java.lang.Class newInstance
java.lang.ClassLoader loadClass(Ljava/lang/String;)Ljava/lang/Class;
java.net.InetAddress getByAddress([B)Ljava/net/InetAddress;
java.net.InetSocketAddress <init>(Ljava/net/InetAddress;I)V
