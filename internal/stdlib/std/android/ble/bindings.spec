android.content.Context getClassLoader()Ljava/lang/ClassLoader; getSystemService(Ljava/lang/String;)Ljava/lang/Object;
android.bluetooth.BluetoothManager getAdapter()Landroid/bluetooth/BluetoothAdapter;
android.bluetooth.BluetoothAdapter isEnabled()Z getBluetoothLeScanner()Landroid/bluetooth/le/BluetoothLeScanner; getRemoteDevice(Ljava/lang/String;)Landroid/bluetooth/BluetoothDevice;
android.bluetooth.le.BluetoothLeScanner startScan(Ljava/util/List;Landroid/bluetooth/le/ScanSettings;Landroid/bluetooth/le/ScanCallback;)V stopScan(Landroid/bluetooth/le/ScanCallback;)V
android.bluetooth.le.ScanCallback -
android.bluetooth.le.ScanFilter -
android.bluetooth.le.ScanFilter$Builder <init>()V setServiceUuid(Landroid/os/ParcelUuid;)Landroid/bluetooth/le/ScanFilter$Builder; build()Landroid/bluetooth/le/ScanFilter;
android.bluetooth.le.ScanSettings -
android.bluetooth.le.ScanSettings$Builder <init>()V setScanMode(I)Landroid/bluetooth/le/ScanSettings$Builder; build()Landroid/bluetooth/le/ScanSettings;
android.bluetooth.le.ScanResult getDevice()Landroid/bluetooth/BluetoothDevice; getRssi()I getScanRecord()Landroid/bluetooth/le/ScanRecord;
android.bluetooth.le.ScanRecord getDeviceName()Ljava/lang/String; getServiceUuids()Ljava/util/List;
android.os.ParcelUuid fromString(Ljava/lang/String;)Landroid/os/ParcelUuid; toString()Ljava/lang/String;
android.bluetooth.BluetoothDevice getAddress()Ljava/lang/String; connectGatt(Landroid/content/Context;ZLandroid/bluetooth/BluetoothGattCallback;I)Landroid/bluetooth/BluetoothGatt;
android.bluetooth.BluetoothGattCallback -
android.bluetooth.BluetoothGatt connect()Z discoverServices()Z getServices()Ljava/util/List; getService(Ljava/util/UUID;)Landroid/bluetooth/BluetoothGattService; readCharacteristic(Landroid/bluetooth/BluetoothGattCharacteristic;)Z writeCharacteristic(Landroid/bluetooth/BluetoothGattCharacteristic;)Z setCharacteristicNotification(Landroid/bluetooth/BluetoothGattCharacteristic;Z)Z writeDescriptor(Landroid/bluetooth/BluetoothGattDescriptor;)Z requestMtu(I)Z disconnect()V close()V getDevice()Landroid/bluetooth/BluetoothDevice;
android.bluetooth.BluetoothGattService getUuid()Ljava/util/UUID; getCharacteristics()Ljava/util/List; getCharacteristic(Ljava/util/UUID;)Landroid/bluetooth/BluetoothGattCharacteristic;
android.bluetooth.BluetoothGattCharacteristic getUuid()Ljava/util/UUID; getProperties()I getDescriptors()Ljava/util/List; getValue()[B setValue([B)Z setWriteType(I)V getDescriptor(Ljava/util/UUID;)Landroid/bluetooth/BluetoothGattDescriptor; getService()Landroid/bluetooth/BluetoothGattService;
android.bluetooth.BluetoothGattDescriptor getUuid()Ljava/util/UUID; setValue([B)Z getCharacteristic()Landroid/bluetooth/BluetoothGattCharacteristic;
java.util.UUID fromString(Ljava/lang/String;)Ljava/util/UUID; toString()Ljava/lang/String;
java.util.List size()I get(I)Ljava/lang/Object;
java.util.ArrayList <init>()V add(Ljava/lang/Object;)Z
java.lang.Class newInstance()Ljava/lang/Object;
java.lang.ClassLoader loadClass(Ljava/lang/String;)Ljava/lang/Class;
