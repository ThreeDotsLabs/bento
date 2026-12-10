package core

func RemEnvTermID(id ID) ID { return ID("hostterm:" + string(id)) }
