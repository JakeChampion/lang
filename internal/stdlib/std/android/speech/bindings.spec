android.content.Context getClassLoader()Ljava/lang/ClassLoader;
java.lang.ClassLoader loadClass(Ljava/lang/String;)Ljava/lang/Class;
java.lang.Class newInstance()Ljava/lang/Object;
android.speech.SpeechRecognizer isRecognitionAvailable(Landroid/content/Context;)Z isOnDeviceRecognitionAvailable(Landroid/content/Context;)Z? createSpeechRecognizer(Landroid/content/Context;)Landroid/speech/SpeechRecognizer; createOnDeviceSpeechRecognizer(Landroid/content/Context;)Landroid/speech/SpeechRecognizer;? setRecognitionListener(Landroid/speech/RecognitionListener;)V startListening(Landroid/content/Intent;)V stopListening()V cancel()V destroy()V
android.speech.RecognitionListener -
android.content.Intent <init>(Ljava/lang/String;)V putExtra(Ljava/lang/String;Ljava/lang/String;)Landroid/content/Intent; putExtra(Ljava/lang/String;Z)Landroid/content/Intent;
android.os.Bundle getStringArrayList(Ljava/lang/String;)Ljava/util/ArrayList;
java.util.ArrayList size()I get(I)Ljava/lang/Object;
java.util.concurrent.atomic.AtomicReference get()Ljava/lang/Object; set(Ljava/lang/Object;)V
