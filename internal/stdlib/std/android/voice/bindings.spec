# The classes of std/android/voice. Write bindings.fern again with
#   jnibind $ANDROID_HOME/platforms/android-34/android.jar bindings.spec
android.content.Context getClassLoader()Ljava/lang/ClassLoader;
java.lang.ClassLoader loadClass(Ljava/lang/String;)Ljava/lang/Class;
java.lang.Class newInstance()Ljava/lang/Object;
android.speech.tts.TextToSpeech <init>(Landroid/content/Context;Landroid/speech/tts/TextToSpeech$OnInitListener;)V setOnUtteranceProgressListener(Landroid/speech/tts/UtteranceProgressListener;)I speak(Ljava/lang/CharSequence;ILandroid/os/Bundle;Ljava/lang/String;)I stop()I shutdown()V setLanguage(Ljava/util/Locale;)I
java.util.Locale forLanguageTag(Ljava/lang/String;)Ljava/util/Locale; getDefault()Ljava/util/Locale;
android.speech.tts.TextToSpeech$OnInitListener -
android.speech.tts.UtteranceProgressListener -
android.os.Bundle -
java.util.concurrent.atomic.AtomicReference get()Ljava/lang/Object; set(Ljava/lang/Object;)V
