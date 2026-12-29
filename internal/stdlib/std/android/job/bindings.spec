# The classes of std/android/job. Write bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.app.job.JobInfo -
android.app.job.JobInfo$Builder <init>(ILandroid/content/ComponentName;)V setMinimumLatency setRequiredNetworkType setPersisted build
android.app.job.JobParameters getJobId
android.app.job.JobScheduler schedule cancel
android.app.job.JobService jobFinished
android.content.ComponentName <init>(Landroid/content/Context;Ljava/lang/String;)V
android.content.Context getSystemService(Ljava/lang/String;)Ljava/lang/Object;
